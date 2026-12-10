package soilgrids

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
	"source_batch", "source_row_index", "period_code", "period_label",
	"period_year", "geo_code", "geo_name", "geo_level", "value", "status",
	"dimensions",
}

// LoadArtifact xác minh manifest, checksum và từng dòng observation trước khi import.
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
	sourcePath, err := safePath(root, manifest.SourceManifest)
	if err != nil {
		return Artifact{}, fmt.Errorf("source_manifest: %w", err)
	}
	outputPath, err := safePath(root, manifest.Output)
	if err != nil {
		return Artifact{}, fmt.Errorf("output: %w", err)
	}
	if err := verifySHA256(sourcePath, manifest.SourceManifestSHA256); err != nil {
		return Artifact{}, fmt.Errorf("source manifest checksum: %w", err)
	}
	if err := verifyBoundary(root, sourcePath, manifest.SourceMetadataSHA256); err != nil {
		return Artifact{}, err
	}
	if err := verifySHA256(outputPath, manifest.OutputSHA256); err != nil {
		return Artifact{}, fmt.Errorf("output checksum: %w", err)
	}
	rows, err := readRows(outputPath, manifest)
	if err != nil {
		return Artifact{}, err
	}
	return Artifact{root, manifestPath, sourcePath, outputPath, manifest, rows}, nil
}

func validateManifest(manifest Manifest) error {
	if manifest.SchemaVersion != 1 || manifest.Status != "completed" {
		return errors.New("manifest must have schema_version=1 and status=completed")
	}
	if strings.TrimSpace(manifest.SourceSnapshot) == "" ||
		strings.TrimSpace(manifest.Source.Code) == "" ||
		strings.TrimSpace(manifest.Source.Name) == "" ||
		strings.TrimSpace(manifest.Source.Publisher) == "" {
		return errors.New("manifest source identity is incomplete")
	}
	if strings.TrimSpace(manifest.Dataset.SourceDatabase) == "" ||
		strings.TrimSpace(manifest.Dataset.SourceTable) == "" ||
		strings.TrimSpace(manifest.Dataset.Title) == "" ||
		strings.TrimSpace(manifest.Dataset.Domain) == "" ||
		strings.TrimSpace(manifest.Dataset.GeographyBoundarySetCode) == "" {
		return errors.New("manifest dataset identity is incomplete")
	}
	if !validJSONObject(manifest.Source.Metadata) || !validJSONObject(manifest.Dataset.Metadata) {
		return errors.New("source and dataset metadata must be JSON objects")
	}
	if len(manifest.PropertyCodes) == 0 || manifest.BatchCount != len(manifest.PropertyCodes) || manifest.ExpectedAreaCount <= 0 {
		return errors.New("manifest property/area counts are invalid")
	}
	if level := manifestAdminLevel(manifest); level != 1 && level != 3 {
		return fmt.Errorf("geography_admin_level must be 1 or 3, got %d", level)
	}
	seen := map[string]bool{}
	for _, code := range manifest.PropertyCodes {
		code = strings.TrimSpace(code)
		if code == "" || seen[code] {
			return fmt.Errorf("blank or duplicate property code %q", code)
		}
		seen[code] = true
	}
	expected := int64(len(manifest.PropertyCodes) * manifest.ExpectedAreaCount)
	if manifest.ExpectedCells != expected || manifest.RowCount != expected {
		return fmt.Errorf("manifest must contain exactly %d cells", expected)
	}
	for label, value := range map[string]string{
		"source_manifest_sha256": manifest.SourceManifestSHA256,
		"source_metadata_sha256": manifest.SourceMetadataSHA256,
		"output_sha256":          manifest.OutputSHA256,
	} {
		if !validSHA256(value) {
			return fmt.Errorf("%s is not a lowercase SHA-256", label)
		}
	}
	return nil
}

func readRows(path string, manifest Manifest) ([]Observation, error) {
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
	properties := map[string]bool{}
	propertyBatches := map[string]int{}
	for index, code := range manifest.PropertyCodes {
		properties[code] = true
		propertyBatches[code] = index + 1
	}
	var datasetMetadata struct {
		Depth string `json:"depth"`
	}
	if err := json.Unmarshal(manifest.Dataset.Metadata, &datasetMetadata); err != nil || strings.TrimSpace(datasetMetadata.Depth) == "" {
		return nil, errors.New("dataset metadata must declare depth")
	}
	counts := map[string]int{}
	seenSource := map[string]bool{}
	seenPropertyArea := map[string]bool{}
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
		if err != nil || batch <= 0 || batch > len(manifest.PropertyCodes) {
			return nil, fmt.Errorf("line %d invalid source_batch", line)
		}
		rowIndex, err := strconv.ParseInt(valueAt("source_row_index"), 10, 64)
		if err != nil || rowIndex < 0 {
			return nil, fmt.Errorf("line %d invalid source_row_index", line)
		}
		level, err := strconv.Atoi(valueAt("geo_level"))
		expectedLevel := manifestAdminLevel(manifest)
		if err != nil || level != int(expectedLevel) || valueAt("geo_code") == "" || valueAt("geo_name") == "" {
			return nil, fmt.Errorf("line %d invalid geography", line)
		}
		if valueAt("period_code") != "" || valueAt("period_label") != "" || valueAt("period_year") != "" {
			return nil, fmt.Errorf("line %d SoilGrids period fields must be blank", line)
		}
		rawValue := valueAt("value")
		var number float64
		if rawValue == "" {
			if !manifest.IncludeNulls || valueAt("status") != "no_coverage" {
				return nil, fmt.Errorf(
					"line %d null soil value requires include_nulls and status=no_coverage",
					line,
				)
			}
		} else {
			number, err = strconv.ParseFloat(rawValue, 64)
			if err != nil || math.IsNaN(number) || math.IsInf(number, 0) || number < 0 {
				return nil, fmt.Errorf("line %d invalid soil value", line)
			}
			if valueAt("status") == "no_coverage" {
				return nil, fmt.Errorf(
					"line %d status=no_coverage requires a null value",
					line,
				)
			}
		}
		var dimensions struct {
			SoilProperty struct {
				Code string `json:"code"`
			} `json:"soil_property"`
			Depth struct {
				Code string `json:"code"`
			} `json:"depth"`
		}
		if err := json.Unmarshal([]byte(valueAt("dimensions")), &dimensions); err != nil {
			return nil, fmt.Errorf("line %d invalid dimensions: %w", line, err)
		}
		propertyCode := strings.TrimSpace(dimensions.SoilProperty.Code)
		depthCode := strings.TrimSpace(dimensions.Depth.Code)
		if !properties[propertyCode] || depthCode != datasetMetadata.Depth {
			return nil, fmt.Errorf("line %d has unsupported property/depth", line)
		}
		if propertyBatches[propertyCode] != batch {
			return nil, fmt.Errorf("line %d property does not match source_batch", line)
		}
		if rawValue != "" && propertyCode == "phh2o" && number > 14 {
			return nil, fmt.Errorf("line %d pH exceeds 14", line)
		}
		if rawValue != "" && (propertyCode == "clay" || propertyCode == "sand" || propertyCode == "silt") && number > 100 {
			return nil, fmt.Errorf("line %d texture percentage exceeds 100", line)
		}
		sourceKey := fmt.Sprintf("%d/%d", batch, rowIndex)
		propertyAreaKey := propertyCode + "/" + valueAt("geo_code")
		if seenSource[sourceKey] || seenPropertyArea[propertyAreaKey] {
			return nil, fmt.Errorf("line %d duplicates source row or property/area", line)
		}
		seenSource[sourceKey], seenPropertyArea[propertyAreaKey] = true, true
		counts[propertyCode]++
		rows = append(rows, Observation{
			batch, rowIndex, valueAt("geo_code"), valueAt("geo_name"), int16(level),
			rawValue, valueAt("status"), valueAt("dimensions"), propertyCode, depthCode,
		})
	}
	if int64(len(rows)) != manifest.RowCount {
		return nil, fmt.Errorf("CSV row count is %d; expected %d", len(rows), manifest.RowCount)
	}
	for _, code := range manifest.PropertyCodes {
		if counts[code] != manifest.ExpectedAreaCount {
			return nil, fmt.Errorf("property %s has %d areas; expected %d", code, counts[code], manifest.ExpectedAreaCount)
		}
	}
	return rows, nil
}

// manifestAdminLevel preserves compatibility with province artifacts produced
// before geography_admin_level was added to the manifest.
func manifestAdminLevel(manifest Manifest) int16 {
	if manifest.GeographyAdminLevel == 0 {
		return 1
	}
	return manifest.GeographyAdminLevel
}

func safePath(root, relative string) (string, error) {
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

func verifyBoundary(root, sourceManifestPath, expected string) error {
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
	path, err := safePath(root, source.BoundarySnapshot)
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
