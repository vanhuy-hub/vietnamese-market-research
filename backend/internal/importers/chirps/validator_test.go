package chirps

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
	directory := writeTestArtifact(t, false)
	artifact, err := LoadArtifact(directory)
	if err != nil {
		t.Fatalf("LoadArtifact() error = %v", err)
	}
	if len(artifact.Rows) != 2 || artifact.Rows[1].PeriodYear != 2021 {
		t.Fatalf("unexpected rows: %+v", artifact.Rows)
	}
}

func TestLoadArtifactRejectsDuplicateProvinceYear(t *testing.T) {
	directory := writeTestArtifact(t, true)
	_, err := LoadArtifact(directory)
	if err == nil || !strings.Contains(err.Error(), "duplicates") {
		t.Fatalf("expected duplicate error, got %v", err)
	}
}

func writeTestArtifact(t *testing.T, duplicate bool) string {
	t.Helper()
	directory := t.TempDir()
	boundary := []byte(`{"type":"FeatureCollection","features":[]}`)
	boundaryPath := filepath.Join(directory, "boundaries.geojson")
	mustWrite(t, boundaryPath, boundary)
	boundarySHA := checksum(boundary)
	sourcePayload, _ := json.Marshal(map[string]any{"boundary_snapshot": "boundaries.geojson", "boundary_snapshot_sha256": boundarySHA})
	sourcePath := filepath.Join(directory, "source_manifest.json")
	mustWrite(t, sourcePath, sourcePayload)
	secondArea, secondYear := "2", "2021"
	if duplicate {
		secondArea, secondYear = "1", "2020"
	}
	csv := "source_batch,source_row_index,admin_area_id,period_code,period_label,period_year,geo_code,geo_name,geo_level,value,status,dimensions\n" +
		"1,0,1,2020,2020,2020,01,Tỉnh A,1,1000,,{}\n" +
		"2,0," + secondArea + "," + secondYear + "," + secondYear + "," + secondYear + ",02,Tỉnh B,1,1100,,{}\n"
	outputPath := filepath.Join(directory, "observations.csv")
	mustWrite(t, outputPath, []byte(csv))
	manifest := Manifest{SchemaVersion: 1, Status: "completed", SourceSnapshot: "test", Source: Source{Code: "chc_chirps_v3", Name: "CHIRPS", Publisher: "CHC", Metadata: json.RawMessage(`{}`)}, Dataset: Dataset{SourceDatabase: "CHIRPS v3", SourceTable: "annual_global_final", Title: "test", Domain: "climate", Dimensions: []string{"Địa phương", "Năm"}, GeographyBoundarySetCode: "vn_admin_2025_34", Metadata: json.RawMessage(`{}`)}, SourceManifest: "source_manifest.json", SourceManifestSHA256: checksum(sourcePayload), SourceMetadataSHA256: boundarySHA, Output: "observations.csv", OutputSHA256: checksum([]byte(csv)), BatchCount: 2, ExpectedAreaCount: 1, ExpectedCells: 2, RowCount: 2, Years: []int{2020, 2021}}
	manifestPayload, _ := json.Marshal(manifest)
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
