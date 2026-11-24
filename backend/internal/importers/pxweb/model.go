package pxweb

// Manifest phản ánh cấu trúc manifest.json được sinh ra
// trong quá trình decode PXWeb JSON-stat sang Silver CSV.
type Manifest struct {
	BatchCount        int      `json:"batch_count"`
	Database          string   `json:"database"`
	DecodedAt         string   `json:"decoded_at"`
	Dimensions        []string `json:"dimensions"`
	ExpectedCells     int64    `json:"expected_cells"`
	IncludeNulls      bool     `json:"include_nulls"`
	Output            string   `json:"output"`
	OutputSHA256      string   `json:"output_sha256"`
	RowCount          int64    `json:"row_count"`
	SourceManifest    string   `json:"source_manifest"`
	SourceManifestSHA string   `json:"source_manifest_hash"`
	SourceMetadataSHA string   `json:"source_metadata_hash"`
	SourceSnapshot    string   `json:"source_snapshot"`
	Status            string   `json:"status"`
	Table             string   `json:"table"`
	Title             string   `json:"title"`
}

// ValidationResult là kết quả kiểm tra một manifest và file
// observations.csv nằm cùng thư mục với manifest đó.
type ValidationResult struct {
	ManifestPath string
	CSVPath      string
	Manifest     Manifest
	ActualRows   int64
	HasGeography bool
	Err          error
}

// DryRunReport tổng hợp toàn bộ quá trình kiểm tra.
// Không chứa bất kỳ thao tác ghi database nào.
type DryRunReport struct {
	TablesDiscovered     int
	Valid                int
	Invalid              int
	ObservationsExpected int64
	GeographyTables      int
	NonGeographyTables   int
	Results              []ValidationResult
}

// ImportOptions xác định chính xác một snapshot cần import.
//
// Nếu Snapshot để trống và có nhiều snapshot của cùng một bảng,
// importer chọn snapshot mới nhất theo source_snapshot.
type ImportOptions struct {
	DataDir  string
	Database string
	Table    string
	Snapshot string
}

// ImportResult mô tả kết quả import một dataset.
type ImportResult struct {
	Database     string
	Table        string
	Title        string
	Snapshot     string
	ImportRunID  int64
	InsertedRows int64
	Skipped      bool
}

// ImportFailure lưu lỗi của một dataset mà không làm mất kết quả
// import của các dataset trước đó.
type ImportFailure struct {
	ManifestPath string
	Database     string
	Table        string
	Err          error
}

// FullImportReport tổng hợp kết quả một lần chạy --all.
type FullImportReport struct {
	TablesDiscovered     int
	Imported             int
	Skipped              int
	Failed               int
	ObservationsExpected int64
	ObservationsInserted int64
	GeographyTables      int
	NonGeographyTables   int
	Failures             []ImportFailure
}
