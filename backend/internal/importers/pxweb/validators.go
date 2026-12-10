package pxweb

import (
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

var numericPattern = regexp.MustCompile(
	`^[+-]?(?:\d+(?:\.\d*)?|\.\d+)(?:[eE][+-]?\d+)?$`,
)

var geographyDimensionNames = map[string]struct{}{
	"Địa phương":         {},
	"Tỉnh, thành phố":    {},
	"Tỉnh/thành phố":     {},
	"Tỉnh/Thành phố":     {},
	"Hạng và địa phương": {},
}

type sourceRowKey struct {
	Batch int
	Index int64
}

// RunDryRun thực hiện discovery và validation mà không kết nối database.
func RunDryRun(root string) (DryRunReport, error) {
	manifestPaths, err := DiscoverManifestPaths(root)
	if err != nil {
		return DryRunReport{}, err
	}

	report := DryRunReport{
		TablesDiscovered: len(manifestPaths),
		Results:          make([]ValidationResult, 0, len(manifestPaths)),
	}

	for _, manifestPath := range manifestPaths {
		result := validateDataset(manifestPath)
		report.Results = append(report.Results, result)

		if result.Err != nil {
			report.Invalid++
			continue
		}

		report.Valid++
		report.ObservationsExpected += result.ActualRows

		if result.HasGeography {
			report.GeographyTables++
		} else {
			report.NonGeographyTables++
		}
	}

	return report, nil
}

func validateDataset(manifestPath string) ValidationResult {
	result := ValidationResult{
		ManifestPath: manifestPath,
		CSVPath: filepath.Join(
			filepath.Dir(manifestPath),
			"observations.csv",
		),
	}

	manifest, err := readManifest(manifestPath)
	if err != nil {
		result.Err = err
		return result
	}

	result.Manifest = manifest
	result.HasGeography = hasGeographyDimension(manifest.Dimensions)

	if err := validateManifest(manifest); err != nil {
		result.Err = fmt.Errorf("validate manifest: %w", err)
		return result
	}

	actualHash, err := fileSHA256(result.CSVPath)
	if err != nil {
		result.Err = fmt.Errorf("hash observations CSV: %w", err)
		return result
	}

	if !strings.EqualFold(actualHash, manifest.OutputSHA256) {
		result.Err = fmt.Errorf(
			"output hash mismatch: expected=%s actual=%s",
			manifest.OutputSHA256,
			actualHash,
		)
		return result
	}

	actualRows, err := validateCSV(result.CSVPath, manifest)
	if err != nil {
		result.Err = err
		return result
	}

	result.ActualRows = actualRows

	if actualRows != manifest.RowCount {
		result.Err = fmt.Errorf(
			"row count mismatch: manifest=%d actual=%d",
			manifest.RowCount,
			actualRows,
		)
		return result
	}

	// Khi decoder giữ cả cell NULL, số dòng CSV phải bằng toàn bộ
	// số cell được dự kiến từ tích kích thước các dimension.
	if manifest.IncludeNulls && actualRows != manifest.ExpectedCells {
		result.Err = fmt.Errorf(
			"expected cells mismatch: expected=%d actual=%d",
			manifest.ExpectedCells,
			actualRows,
		)
		return result
	}

	return result
}

func readManifest(path string) (Manifest, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return Manifest{}, fmt.Errorf("read manifest %q: %w", path, err)
	}

	var manifest Manifest
	if err := json.Unmarshal(content, &manifest); err != nil {
		return Manifest{}, fmt.Errorf("decode manifest %q: %w", path, err)
	}

	return manifest, nil
}

func validateManifest(manifest Manifest) error {
	if strings.TrimSpace(manifest.Database) == "" {
		return errors.New("database is blank")
	}
	if strings.TrimSpace(manifest.Table) == "" {
		return errors.New("table is blank")
	}
	if strings.TrimSpace(manifest.Title) == "" {
		return errors.New("title is blank")
	}
	if strings.TrimSpace(manifest.SourceSnapshot) == "" {
		return errors.New("source_snapshot is blank")
	}
	if manifest.Status != "completed" {
		return fmt.Errorf(
			"manifest status must be completed, got %q",
			manifest.Status,
		)
	}
	if manifest.BatchCount <= 0 {
		return fmt.Errorf(
			"batch_count must be positive, got %d",
			manifest.BatchCount,
		)
	}
	if manifest.RowCount < 0 {
		return fmt.Errorf(
			"row_count must not be negative, got %d",
			manifest.RowCount,
		)
	}
	if manifest.ExpectedCells < 0 {
		return fmt.Errorf(
			"expected_cells must not be negative, got %d",
			manifest.ExpectedCells,
		)
	}
	if len(manifest.Dimensions) == 0 {
		return errors.New("dimensions is empty")
	}
	if manifest.ReferencePeriod != nil {
		reference := manifest.ReferencePeriod
		if reference.Mode != "fixed" {
			return fmt.Errorf(
				"reference_period.mode must be fixed, got %q",
				reference.Mode,
			)
		}
		if reference.Year < 1800 || reference.Year > 2200 {
			return fmt.Errorf(
				"reference_period.year is outside supported range: %d",
				reference.Year,
			)
		}
		if reference.Kind != "annual_flow" && reference.Kind != "stock_as_of" {
			return fmt.Errorf(
				"reference_period.kind is invalid: %q",
				reference.Kind,
			)
		}
		if strings.TrimSpace(reference.Label) == "" ||
			strings.TrimSpace(reference.Source) == "" {
			return errors.New(
				"reference_period label and source must not be blank",
			)
		}
		for _, dimension := range manifest.Dimensions {
			if dimension == "Năm" {
				return errors.New(
					"reference_period must not be set when dimension Năm exists",
				)
			}
		}
	}

	hashes := map[string]string{
		"output_sha256":        manifest.OutputSHA256,
		"source_manifest_hash": manifest.SourceManifestSHA,
		"source_metadata_hash": manifest.SourceMetadataSHA,
	}

	for name, value := range hashes {
		if !isSHA256(value) {
			return fmt.Errorf("%s is not a valid SHA-256", name)
		}
	}

	return nil
}

func validateCSV(path string, manifest Manifest) (int64, error) {
	file, err := os.Open(path)
	if err != nil {
		return 0, fmt.Errorf("open observations CSV %q: %w", path, err)
	}
	defer file.Close()

	reader := csv.NewReader(file)
	reader.ReuseRecord = true

	header, err := reader.Read()
	if err != nil {
		return 0, fmt.Errorf("read CSV header %q: %w", path, err)
	}

	columns, err := buildColumnIndex(header)
	if err != nil {
		return 0, fmt.Errorf("validate CSV header %q: %w", path, err)
	}

	requiredColumns := []string{
		"source_database",
		"source_table",
		"source_snapshot",
		"source_batch",
		"__index",
		"value",
	}

	for _, name := range requiredColumns {
		if _, exists := columns[name]; !exists {
			return 0, fmt.Errorf("CSV is missing required column %q", name)
		}
	}

	for _, dimension := range manifest.Dimensions {
		if _, exists := columns[dimension]; !exists {
			return 0, fmt.Errorf(
				"CSV is missing dimension label column %q",
				dimension,
			)
		}

		codeColumn := dimension + "__code"
		if _, exists := columns[codeColumn]; !exists {
			return 0, fmt.Errorf(
				"CSV is missing dimension code column %q",
				codeColumn,
			)
		}
	}

	seenRows := make(map[sourceRowKey]struct{})
	var rowCount int64
	csvLine := 1

	for {
		record, readErr := reader.Read()
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			return 0, fmt.Errorf(
				"read CSV line %d: %w",
				csvLine+1,
				readErr,
			)
		}

		csvLine++
		rowCount++

		if err := validateCSVRecord(
			record,
			columns,
			manifest,
			seenRows,
		); err != nil {
			return 0, fmt.Errorf("CSV line %d: %w", csvLine, err)
		}
	}

	return rowCount, nil
}

func validateCSVRecord(
	record []string,
	columns map[string]int,
	manifest Manifest,
	seenRows map[sourceRowKey]struct{},
) error {
	valueAt := func(column string) string {
		return strings.TrimSpace(record[columns[column]])
	}

	if actual := valueAt("source_database"); actual != manifest.Database {
		return fmt.Errorf(
			"source_database mismatch: expected=%q actual=%q",
			manifest.Database,
			actual,
		)
	}

	if actual := valueAt("source_table"); actual != manifest.Table {
		return fmt.Errorf(
			"source_table mismatch: expected=%q actual=%q",
			manifest.Table,
			actual,
		)
	}

	if actual := valueAt("source_snapshot"); actual != manifest.SourceSnapshot {
		return fmt.Errorf(
			"source_snapshot mismatch: expected=%q actual=%q",
			manifest.SourceSnapshot,
			actual,
		)
	}

	batch, err := strconv.Atoi(valueAt("source_batch"))
	if err != nil {
		return fmt.Errorf("parse source_batch: %w", err)
	}
	if batch <= 0 {
		return fmt.Errorf("source_batch must be positive, got %d", batch)
	}

	sourceIndex, err := strconv.ParseInt(valueAt("__index"), 10, 64)
	if err != nil {
		return fmt.Errorf("parse __index: %w", err)
	}
	if sourceIndex < 0 {
		return fmt.Errorf("__index must not be negative, got %d", sourceIndex)
	}

	key := sourceRowKey{
		Batch: batch,
		Index: sourceIndex,
	}

	if _, duplicated := seenRows[key]; duplicated {
		return fmt.Errorf(
			"duplicate source row: batch=%d index=%d",
			batch,
			sourceIndex,
		)
	}
	seenRows[key] = struct{}{}

	rawValue := valueAt("value")
	if rawValue != "" && !numericPattern.MatchString(rawValue) {
		return fmt.Errorf("invalid numeric value %q", rawValue)
	}

	return nil
}

func buildColumnIndex(header []string) (map[string]int, error) {
	columns := make(map[string]int, len(header))

	for index, rawName := range header {
		name := strings.TrimSpace(strings.TrimPrefix(rawName, "\uFEFF"))
		if name == "" {
			return nil, fmt.Errorf("column %d has a blank name", index+1)
		}

		if _, duplicated := columns[name]; duplicated {
			return nil, fmt.Errorf("duplicate CSV column %q", name)
		}

		columns[name] = index
	}

	return columns, nil
}

func fileSHA256(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("open file %q: %w", path, err)
	}
	defer file.Close()

	hasher := sha256.New()
	if _, err := io.Copy(hasher, file); err != nil {
		return "", fmt.Errorf("calculate SHA-256 for %q: %w", path, err)
	}

	return hex.EncodeToString(hasher.Sum(nil)), nil
}

func isSHA256(value string) bool {
	if len(value) != sha256.Size*2 {
		return false
	}

	_, err := hex.DecodeString(value)
	return err == nil
}

func hasGeographyDimension(dimensions []string) bool {
	for _, dimension := range dimensions {
		if _, exists := geographyDimensionNames[dimension]; exists {
			return true
		}
	}

	return false
}
