package domains

import (
	"encoding/json"
	"errors"
)

var (
	ErrAdminAreaNotFound = errors.New(
		"admin area not found",
	)
	ErrBoundarySetNotFound = errors.New(
		"boundary set not found",
	)
)

type AdminAreaSearchFilter struct {
	BoundarySetID int64
	Name          string
	Limit         int32
	Offset        int32
}

// BoundarySet là một phiên bản địa giới hành chính có thể được người dùng
// lựa chọn. IsActive chỉ biểu thị phiên bản mặc định khi request không truyền
// boundary_code; lựa chọn của từng người dùng không làm thay đổi cột này.
type BoundarySet struct {
	ID             int64
	Code           string
	Name           string
	SourceName     string
	SourceURL      string
	EffectiveFrom  string
	EffectiveTo    string
	SRID           int32
	IsActive       bool
	ProvinceCount  int64
	ChildAreaCount int64
	TotalAreaCount int64
}

type AdminAreaSearchResult struct {
	ID         int64
	Code       string
	Name       string
	FullName   string
	AdminLevel int16
	AdminType  string
	ParentID   *int64
	ParentCode *string
	ParentName *string
}

type AdminAreaDetail struct {
	ID         int64
	Code       string
	Name       string
	FullName   string
	AdminLevel int16
	AdminType  string

	ParentID   *int64
	ParentCode *string
	ParentName *string

	BoundarySetID int64
	BoundaryCode  string
	BoundaryName  string

	// Thứ tự: longitude, latitude.
	Center [2]float64

	// Thứ tự: minLng, minLat, maxLng, maxLat.
	BBox [4]float64

	Geometry json.RawMessage
}

// GeographySummary là số lượng đơn vị hành chính của boundary set
// đang hoạt động.
type GeographySummary struct {
	ProvinceCount    int64
	CommuneCount     int64
	WardCount        int64
	SpecialZoneCount int64
	TotalAreaCount   int64
}

// ProvinceSummary là read model nhẹ cho trang danh sách tỉnh.
// Không chứa geometry để tránh response quá lớn.
type ProvinceSummary struct {
	ID         int64
	Code       string
	Name       string
	FullName   string
	AdminLevel int16
	AdminType  string

	AreaSquareKM     *float64
	PostalCodePrefix *string

	CommuneCount     int64
	WardCount        int64
	TownshipCount    int64
	SpecialZoneCount int64
	TotalChildren    int64
}

// ProvinceDetail chỉ được dùng khi người dùng mở một tỉnh.
// Geometry là GeoJSON geometry, không phải FeatureCollection.
type ProvinceDetail struct {
	ProvinceSummary

	BoundarySetID int64
	BoundaryCode  string
	BoundaryName  string

	// Thứ tự: longitude, latitude.
	Center [2]float64

	// Thứ tự: minLng, minLat, maxLng, maxLat.
	BBox [4]float64

	Geometry json.RawMessage
}

// WardSummary là dữ liệu nhẹ cho danh sách xã/phường của một tỉnh.
type WardSummary struct {
	ID         int64
	Code       string
	Name       string
	FullName   string
	AdminLevel int16
	AdminType  string

	ParentID   int64
	ParentCode string
	ParentName string

	AreaSquareKM *float64
	PostalCode   *string
	ComparisonMetrics json.RawMessage
}

// WardBoundary là read model dành riêng cho lớp bản đồ hành chính cấp xã.
// Các thuộc tính thống kê không được đưa vào đây để payload GeoJSON gọn hơn.
type WardBoundary struct {
	ID        int64
	Code      string
	Name      string
	FullName  string
	AdminType string
	Geometry  json.RawMessage
}

// WardDetail dùng cho trang chi tiết xã/phường và bản đồ.
type WardDetail struct {
	WardSummary

	BoundarySetID int64
	BoundaryCode  string
	BoundaryName  string

	Center   [2]float64
	BBox     [4]float64
	Geometry json.RawMessage
	PopulationSnapshot json.RawMessage
}
