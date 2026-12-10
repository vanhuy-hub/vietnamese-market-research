package chirps

import (
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

var requiredColumns = []string{
	"source_batch", "source_row_index", "admin_area_id", "period_code",
	"period_label", "period_year", "geo_code", "geo_name", "geo_level",
	"value", "status", "dimensions",
}

// LoadArtifact verifies paths, checksums, manifest invariants and every CSV row.
func LoadArtifact(directory string) (Artifact, error) {
	if strings.TrimSpace(directory) == "" {
		return Artifact{}, errors.New("artifact directory is required")
	}
	root, err := filepath.Abs(strings.TrimSpace(directory))
	if err != nil {
		return Artifact{}, fmt.Errorf("resolve artifact directory: %w", err)
	}
	manifestPath := filepath.Join(root, "manifest.json")
	payload, err := os.ReadFile(manifestPath)
	if err != nil {
		return Artifact{}, fmt.Errorf("read manifest: %w", err)
	}
	var manifest Manifest
	if err := json.Unmarshal(payload, &manifest); err != nil {
		return Artifact{}, fmt.Errorf("decode manifest: %w", err)
	}
	if manifest.GeographyAdminLevel == 0 {
		manifest.GeographyAdminLevel = 1
	}
	if err := validateManifest(manifest); err != nil {
		return Artifact{}, err
	}
	sourcePath, err := safeArtifactPath(root, manifest.SourceManifest)
	if err != nil {
		return Artifact{}, fmt.Errorf("source_manifest: %w", err)
	}
	outputPath, err := safeArtifactPath(root, manifest.Output)
	if err != nil {
		return Artifact{}, fmt.Errorf("output: %w", err)
	}
	if err := verifySHA256(sourcePath, manifest.SourceManifestSHA256); err != nil {
		return Artifact{}, fmt.Errorf("source manifest checksum: %w", err)
	}
	if err := verifyBoundarySnapshot(root, sourcePath, manifest.SourceMetadataSHA256); err != nil {
		return Artifact{}, err
	}
	if err := verifySHA256(outputPath, manifest.OutputSHA256); err != nil {
		return Artifact{}, fmt.Errorf("output checksum: %w", err)
	}
	rows, err := readObservations(outputPath, manifest)
	if err != nil {
		return Artifact{}, err
	}
	return Artifact{root, manifestPath, sourcePath, outputPath, manifest, rows}, nil
}

func validateManifest(m Manifest) error {
	if m.SchemaVersion != 1 || m.Status != "completed" {
		return fmt.Errorf("manifest must have schema_version=1 and status=completed")
	}
	if strings.TrimSpace(m.SourceSnapshot) == "" || strings.TrimSpace(m.Source.Code) == "" ||
		strings.TrimSpace(m.Source.Name) == "" || strings.TrimSpace(m.Source.Publisher) == "" {
		return errors.New("manifest source identity is incomplete")
	}
	if strings.TrimSpace(m.Dataset.SourceDatabase) == "" || strings.TrimSpace(m.Dataset.SourceTable) == "" ||
		strings.TrimSpace(m.Dataset.Title) == "" || strings.TrimSpace(m.Dataset.Domain) == "" ||
		strings.TrimSpace(m.Dataset.GeographyBoundarySetCode) == "" {
		return errors.New("manifest dataset identity is incomplete")
	}
	if !validJSONObject(m.Source.Metadata) || !validJSONObject(m.Dataset.Metadata) {
		return errors.New("source and dataset metadata must be JSON objects")
	}
	if m.ExpectedAreaCount <= 0 || len(m.Years) == 0 || m.BatchCount != len(m.Years) {
		return errors.New("manifest year/area counts are invalid")
	}
	if level := manifestAdminLevel(m); level != 1 && level != 3 {
		return fmt.Errorf("geography_admin_level must be 1 or 3, got %d", level)
	}
	seenYears := map[int]bool{}
	for _, year := range m.Years {
		if year < 1981 || year > 2200 || seenYears[year] {
			return fmt.Errorf("invalid or duplicate year %d", year)
		}
		seenYears[year] = true
	}
	expected := int64(m.ExpectedAreaCount * len(m.Years))
	if m.ExpectedCells != expected || m.RowCount != expected {
		return fmt.Errorf("manifest must contain exactly %d cells", expected)
	}
	for label, value := range map[string]string{
		"source_manifest_sha256": m.SourceManifestSHA256,
		"source_metadata_sha256": m.SourceMetadataSHA256,
		"output_sha256":          m.OutputSHA256,
	} {
		if !validSHA256(value) {
			return fmt.Errorf("%s is not a lowercase SHA-256", label)
		}
	}
	return nil
}

func readObservations(path string, manifest Manifest) ([]Observation, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open observations CSV: %w", err)
	}
	defer file.Close()
	reader := csv.NewReader(file)
	header, err := reader.Read()
	if err != nil {
		return nil, fmt.Errorf("read observations header: %w", err)
	}
	columns := map[string]int{}
	for index, name := range header {
		columns[strings.TrimSpace(name)] = index
	}
	for _, name := range requiredColumns {
		if _, ok := columns[name]; !ok {
			return nil, fmt.Errorf("missing CSV column %q", name)
		}
	}
	years := map[int]bool{}
	for _, year := range manifest.Years {
		years[year] = true
	}
	counts := map[int]int{}
	seenSource := map[string]bool{}
	seenAreaYear := map[string]bool{}
	rows := make([]Observation, 0, manifest.RowCount)
	for line := 2; ; line++ {
		record, readErr := reader.Read()
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			return nil, fmt.Errorf("read CSV line %d: %w", line, readErr)
		}
		valueAt := func(name string) string { return strings.TrimSpace(record[columns[name]]) }
		batch, err := strconv.Atoi(valueAt("source_batch"))
		if err != nil || batch <= 0 {
			return nil, fmt.Errorf("line %d invalid source_batch", line)
		}
		rowIndex, err := strconv.ParseInt(valueAt("source_row_index"), 10, 64)
		if err != nil || rowIndex < 0 {
			return nil, fmt.Errorf("line %d invalid source_row_index", line)
		}
		areaID, err := strconv.ParseInt(valueAt("admin_area_id"), 10, 64)
		if err != nil || areaID <= 0 {
			return nil, fmt.Errorf("line %d invalid admin_area_id", line)
		}
		year, err := strconv.Atoi(valueAt("period_year"))
		if err != nil || !years[year] {
			return nil, fmt.Errorf("line %d invalid period_year", line)
		}
		geoLevel, err := strconv.Atoi(valueAt("geo_level"))
		expectedLevel := manifestAdminLevel(manifest)
		if err != nil || geoLevel != int(expectedLevel) {
			return nil, fmt.Errorf(
				"line %d geo_level must be %d",
				line,
				expectedLevel,
			)
		}
		rawValue := valueAt("value")
		if rawValue == "" {
			if !manifest.IncludeNulls || valueAt("status") != "no_coverage" {
				return nil, fmt.Errorf(
					"line %d null precipitation requires include_nulls and status=no_coverage",
					line,
				)
			}
		} else {
			numeric, err := strconv.ParseFloat(rawValue, 64)
			if err != nil || math.IsNaN(numeric) || math.IsInf(numeric, 0) || numeric < 0 {
				return nil, fmt.Errorf("line %d invalid precipitation value", line)
			}
			if valueAt("status") == "no_coverage" {
				return nil, fmt.Errorf(
					"line %d status=no_coverage requires a null value",
					line,
				)
			}
		}
		if valueAt("period_code") != strconv.Itoa(year) || valueAt("period_label") != strconv.Itoa(year) || valueAt("geo_code") == "" || valueAt("geo_name") == "" {
			return nil, fmt.Errorf("line %d has inconsistent period or geography", line)
		}
		var dimensions map[string]any
		if err := json.Unmarshal([]byte(valueAt("dimensions")), &dimensions); err != nil || dimensions == nil {
			return nil, fmt.Errorf("line %d dimensions must be a JSON object", line)
		}
		sourceKey := fmt.Sprintf("%d/%d", batch, rowIndex)
		areaYearKey := fmt.Sprintf("%d/%d", areaID, year)
		if seenSource[sourceKey] || seenAreaYear[areaYearKey] {
			return nil, fmt.Errorf("line %d duplicates source row or area/year", line)
		}
		seenSource[sourceKey], seenAreaYear[areaYearKey] = true, true
		counts[year]++
		rows = append(rows, Observation{batch, rowIndex, areaID, valueAt("period_code"), valueAt("period_label"), int16(year), valueAt("geo_code"), valueAt("geo_name"), int16(geoLevel), rawValue, valueAt("status"), valueAt("dimensions")})
	}
	if int64(len(rows)) != manifest.RowCount {
		return nil, fmt.Errorf("CSV row count is %d; expected %d", len(rows), manifest.RowCount)
	}
	for _, year := range manifest.Years {
		if counts[year] != manifest.ExpectedAreaCount {
			return nil, fmt.Errorf("year %d has %d areas; expected %d", year, counts[year], manifest.ExpectedAreaCount)
		}
	}
	return rows, nil
}

// manifestAdminLevel keeps artifacts produced before this field was added
// compatible: the original CHIRPS pipeline only emitted province rows.
func manifestAdminLevel(manifest Manifest) int16 {
	if manifest.GeographyAdminLevel == 0 {
		return 1
	}
	return manifest.GeographyAdminLevel
}

func safeArtifactPath(root, relative string) (string, error) {
	if strings.TrimSpace(relative) == "" || filepath.IsAbs(relative) {
		return "", errors.New("path must be a non-empty relative path")
	}
	path := filepath.Clean(filepath.Join(root, relative))
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", errors.New("path escapes artifact directory")
	}
	return path, nil
}

func verifyBoundarySnapshot(root, sourceManifestPath, expected string) error {
	payload, err := os.ReadFile(sourceManifestPath)
	if err != nil {
		return err
	}
	var source struct {
		BoundarySnapshot string `json:"boundary_snapshot"`
		BoundarySHA      string `json:"boundary_snapshot_sha256"`
	}
	if err := json.Unmarshal(payload, &source); err != nil {
		return fmt.Errorf("decode source manifest: %w", err)
	}
	if source.BoundarySHA != expected {
		return errors.New("boundary checksum differs between manifests")
	}
	path, err := safeArtifactPath(root, source.BoundarySnapshot)
	if err != nil {
		return fmt.Errorf("boundary snapshot: %w", err)
	}
	if err := verifySHA256(path, expected); err != nil {
		return fmt.Errorf("boundary snapshot checksum: %w", err)
	}
	return nil
}

func verifySHA256(path, expected string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return err
	}
	actual := hex.EncodeToString(hash.Sum(nil))
	if actual != expected {
		return fmt.Errorf("expected %s, got %s", expected, actual)
	}
	return nil
}

func validSHA256(value string) bool {
	if len(value) != 64 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil && value == strings.ToLower(value)
}
func validJSONObject(value json.RawMessage) bool {
	var object map[string]any
	return json.Unmarshal(value, &object) == nil && object != nil
}
