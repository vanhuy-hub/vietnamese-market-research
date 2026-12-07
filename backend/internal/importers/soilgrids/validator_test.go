package soilgrids

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadArtifact(t *testing.T) {
	directory := writeTestArtifact(t, false, false)

	artifact, err := LoadArtifact(directory)
	if err != nil {
		t.Fatalf("LoadArtifact() error = %v", err)
	}
	if len(artifact.Rows) != 2 {
		t.Fatalf("row count = %d; want 2", len(artifact.Rows))
	}
	if artifact.Rows[0].PropertyCode != "phh2o" || artifact.Rows[0].DepthCode != "0-5cm" {
		t.Fatalf("unexpected first row: %+v", artifact.Rows[0])
	}
}

func TestLoadArtifactRejectsDuplicatePropertyProvince(t *testing.T) {
	directory := writeTestArtifact(t, true, false)

	_, err := LoadArtifact(directory)
	if err == nil || !strings.Contains(err.Error(), "duplicates") {
		t.Fatalf("expected duplicate error, got %v", err)
	}
}

func TestLoadArtifactRejectsOutputChecksumMismatch(t *testing.T) {
	directory := writeTestArtifact(t, false, true)

	_, err := LoadArtifact(directory)
	if err == nil || !strings.Contains(err.Error(), "output checksum") {
		t.Fatalf("expected checksum error, got %v", err)
	}
}

func writeTestArtifact(t *testing.T, duplicate, corruptChecksum bool) string {
	t.Helper()
	directory := t.TempDir()

	boundary := []byte(`{"type":"FeatureCollection","features":[]}`)
	mustWrite(t, filepath.Join(directory, "boundaries.geojson"), boundary)
	boundarySHA := checksum(boundary)

	sourcePayload, err := json.Marshal(map[string]any{
		"boundary_snapshot":        "boundaries.geojson",
		"boundary_snapshot_sha256": boundarySHA,
	})
	if err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(directory, "source_manifest.json"), sourcePayload)

	secondCode := "02"
	if duplicate {
		secondCode = "01"
	}
	dimensions := `{"soil_property":{"code":"phh2o","label":"pH đất trong nước"},"depth":{"code":"0-5cm","label":"0-5cm"},"prediction":"mean","resolution_m":1000,"unit":"pH"}`
	csvPayload := []byte(
		"source_batch,source_row_index,period_code,period_label,period_year,geo_code,geo_name,geo_level,value,status,dimensions\n" +
			"1,0,,,,01,Tỉnh A,1,5.500000,,\"" + strings.ReplaceAll(dimensions, "\"", "\"\"") + "\"\n" +
			"1,1,,,," + secondCode + ",Tỉnh B,1,6.250000,,\"" + strings.ReplaceAll(dimensions, "\"", "\"\"") + "\"\n",
	)
	mustWrite(t, filepath.Join(directory, "observations.csv"), csvPayload)
	outputSHA := checksum(csvPayload)
	if corruptChecksum {
		outputSHA = strings.Repeat("0", 64)
	}

	manifest := Manifest{
		SchemaVersion:  1,
		Status:         "completed",
		CreatedAt:      "2026-12-07T00:00:00Z",
		SourceSnapshot: "20261207T000000Z",
		Source: Source{
			Code:      "isric_soilgrids",
			Name:      "ISRIC SoilGrids 2.0",
			Publisher: "ISRIC - World Soil Information",
			Metadata:  json.RawMessage(`{}`),
		},
		Dataset: Dataset{
			SourceDatabase:           "SoilGrids 2.0",
			SourceTable:              "soil_0_5cm_mean_1000m",
			Title:                    "SoilGrids test",
			Domain:                   "soil",
			Dimensions:               []string{"soil_property", "depth"},
			GeographyBoundarySetCode: "vn_admin_2025_34",
			Metadata:                 json.RawMessage(`{"depth":"0-5cm"}`),
		},
		SourceManifest:       "source_manifest.json",
		SourceManifestSHA256: checksum(sourcePayload),
		SourceMetadataSHA256: boundarySHA,
		Output:               "observations.csv",
		OutputSHA256:         outputSHA,
		BatchCount:           1,
		PropertyCodes:        []string{"phh2o"},
		ExpectedAreaCount:    2,
		ExpectedCells:        2,
		RowCount:             2,
		IncludeNulls:         false,
	}
	manifestPayload, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(directory, "manifest.json"), manifestPayload)

	return directory
}

func mustWrite(t *testing.T, path string, payload []byte) {
	t.Helper()
	if err := os.WriteFile(path, payload, 0o600); err != nil {
		t.Fatal(err)
	}
}

func checksum(payload []byte) string {
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:])
}
