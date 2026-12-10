// Package chirps validates and imports annual CHIRPS Silver artifacts.
package chirps

import "encoding/json"

// Manifest is the contract produced by the Python raster pipeline.
type Manifest struct {
	SchemaVersion        int     `json:"schema_version"`
	Status               string  `json:"status"`
	CreatedAt            string  `json:"created_at"`
	SourceSnapshot       string  `json:"source_snapshot"`
	GeographyAdminLevel  int16   `json:"geography_admin_level"`
	Source               Source  `json:"source"`
	Dataset              Dataset `json:"dataset"`
	SourceManifest       string  `json:"source_manifest"`
	SourceManifestSHA256 string  `json:"source_manifest_sha256"`
	SourceMetadataSHA256 string  `json:"source_metadata_sha256"`
	Output               string  `json:"output"`
	OutputSHA256         string  `json:"output_sha256"`
	BatchCount           int     `json:"batch_count"`
	ExpectedAreaCount    int     `json:"expected_area_count"`
	ExpectedCells        int64   `json:"expected_cells"`
	RowCount             int64   `json:"row_count"`
	IncludeNulls         bool    `json:"include_nulls"`
	Years                []int   `json:"years"`
}

type Source struct {
	Code      string          `json:"code"`
	Name      string          `json:"name"`
	Publisher string          `json:"publisher"`
	BaseURL   string          `json:"base_url"`
	Metadata  json.RawMessage `json:"metadata"`
}

type Dataset struct {
	SourceDatabase           string          `json:"source_database"`
	SourceTable              string          `json:"source_table"`
	Title                    string          `json:"title"`
	Domain                   string          `json:"domain"`
	Dimensions               []string        `json:"dimensions"`
	GeographyBoundarySetCode string          `json:"geography_boundary_set_code"`
	Metadata                 json.RawMessage `json:"metadata"`
}

type Observation struct {
	SourceBatch    int
	SourceRowIndex int64
	AdminAreaID    int64
	PeriodCode     string
	PeriodLabel    string
	PeriodYear     int16
	GeoCode        string
	GeoName        string
	GeoLevel       int16
	Value          string
	Status         string
	Dimensions     string
}

type Artifact struct {
	Directory          string
	ManifestPath       string
	SourceManifestPath string
	OutputPath         string
	Manifest           Manifest
	Rows               []Observation
}

type ImportResult struct {
	ImportRunID  int64
	InsertedRows int64
	AdminLevel   int16
	Skipped      bool
}
