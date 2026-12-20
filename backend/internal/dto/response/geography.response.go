package response

import "encoding/json"

// BoundarySet là contract nhẹ cho bộ chọn phiên bản địa giới ở frontend.
// Các count giúp UI giải thích rõ bộ cũ hiện chỉ có dữ liệu cấp tỉnh.
type BoundarySet struct {
	ID             int64  `json:"id"`
	Code           string `json:"code"`
	Name           string `json:"name"`
	SourceName     string `json:"source_name"`
	SourceURL      string `json:"source_url,omitempty"`
	EffectiveFrom  string `json:"effective_from,omitempty"`
	EffectiveTo    string `json:"effective_to,omitempty"`
	SRID           int32  `json:"srid"`
	IsActive       bool   `json:"is_active"`
	ProvinceCount  int64  `json:"province_count"`
	ChildAreaCount int64  `json:"child_area_count"`
	TotalAreaCount int64  `json:"total_area_count"`
}

type AdminAreaSearchItem struct {
	ID         int64   `json:"id"`
	Code       string  `json:"code"`
	Name       string  `json:"name"`
	FullName   string  `json:"full_name"`
	AdminLevel int16   `json:"admin_level"`
	AdminType  string  `json:"admin_type"`
	ParentID   *int64  `json:"parent_id,omitempty"`
	ParentCode *string `json:"parent_code,omitempty"`
	ParentName *string `json:"parent_name,omitempty"`
}

type AdminAreaDetail struct {
	ID         int64  `json:"id"`
	Code       string `json:"code"`
	Name       string `json:"name"`
	FullName   string `json:"full_name"`
	AdminLevel int16  `json:"admin_level"`
	AdminType  string `json:"admin_type"`

	ParentID   *int64  `json:"parent_id,omitempty"`
	ParentCode *string `json:"parent_code,omitempty"`
	ParentName *string `json:"parent_name,omitempty"`

	BoundarySetID int64  `json:"boundary_set_id"`
	BoundaryCode  string `json:"boundary_code"`
	BoundaryName  string `json:"boundary_name"`

	Center [2]float64 `json:"center"`
	BBox   [4]float64 `json:"bbox"`

	Geometry json.RawMessage `json:"geometry"`
}

// GeographySummary là contract của GET /geography/summary.
type GeographySummary struct {
	ProvinceCount    int64 `json:"province_count"`
	CommuneCount     int64 `json:"commune_count"`
	WardCount        int64 `json:"ward_count"`
	SpecialZoneCount int64 `json:"special_zone_count"`
	TotalAreaCount   int64 `json:"total_area_count"`
}

// ProvinceSummary không mang geometry nên phù hợp cho danh sách 34 tỉnh.
type ProvinceSummary struct {
	ID         int64  `json:"id"`
	Code       string `json:"code"`
	Name       string `json:"name"`
	FullName   string `json:"full_name"`
	AdminLevel int16  `json:"admin_level"`
	AdminType  string `json:"admin_type"`

	AreaSquareKM     *float64 `json:"area_km2"`
	PostalCodePrefix *string  `json:"postal_code_prefix,omitempty"`

	CommuneCount     int64 `json:"commune_count"`
	WardCount        int64 `json:"ward_count"`
	TownshipCount    int64 `json:"township_count"`
	SpecialZoneCount int64 `json:"special_zone_count"`
	TotalChildren    int64 `json:"total_children"`
}

// ProvinceDetail nhúng ProvinceSummary.
// encoding/json sẽ đưa các field nhúng ra cùng cấp trong JSON.
type ProvinceDetail struct {
	ProvinceSummary

	BoundarySetID int64           `json:"boundary_set_id"`
	BoundaryCode  string          `json:"boundary_code"`
	BoundaryName  string          `json:"boundary_name"`
	Center        [2]float64      `json:"center"`
	BBox          [4]float64      `json:"bbox"`
	Geometry      json.RawMessage `json:"geometry"`
}

type WardSummary struct {
	ID         int64  `json:"id"`
	Code       string `json:"code"`
	Name       string `json:"name"`
	FullName   string `json:"full_name"`
	AdminLevel int16  `json:"admin_level"`
	AdminType  string `json:"admin_type"`

	ParentID   int64  `json:"parent_id"`
	ParentCode string `json:"parent_code"`
	ParentName string `json:"parent_name"`

	AreaSquareKM *float64 `json:"area_km2"`
	PostalCode   *string  `json:"postal_code,omitempty"`
	ComparisonMetrics json.RawMessage `json:"comparison_metrics,omitempty"`
}

type WardDetail struct {
	WardSummary

	BoundarySetID int64           `json:"boundary_set_id"`
	BoundaryCode  string          `json:"boundary_code"`
	BoundaryName  string          `json:"boundary_name"`
	Center        [2]float64      `json:"center"`
	BBox          [4]float64      `json:"bbox"`
	Geometry      json.RawMessage `json:"geometry"`
	PopulationSnapshot json.RawMessage `json:"population_snapshot,omitempty"`
}

// WardBoundaryFeatureCollection tuân theo GeoJSON để có thể truyền trực tiếp
// vào map.addSource({ type: "geojson" }) ở frontend.
type WardBoundaryFeatureCollection struct {
	Type     string                `json:"type"`
	Features []WardBoundaryFeature `json:"features"`
}

type WardBoundaryFeature struct {
	Type       string                 `json:"type"`
	ID         int64                  `json:"id"`
	Properties WardBoundaryProperties `json:"properties"`
	Geometry   json.RawMessage        `json:"geometry"`
}

type WardBoundaryProperties struct {
	Code      string `json:"code"`
	Name      string `json:"name"`
	FullName  string `json:"full_name"`
	AdminType string `json:"admin_type"`
}
