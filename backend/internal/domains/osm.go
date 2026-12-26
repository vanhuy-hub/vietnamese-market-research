package domains

import (
	"encoding/json"
	"errors"
)

var (
	ErrOSMBoundarySetNotFound = errors.New("OSM boundary set not found")
	ErrOSMAdminAreaNotFound   = errors.New("OSM admin area not found")
	ErrOSMFeatureNotFound     = errors.New("OSM feature not found")
)

type OSMFeatureType string

const (
	OSMMajorRoad       OSMFeatureType = "major_road"
	OSMLocalRoad       OSMFeatureType = "local_road"
	OSMAlley           OSMFeatureType = "alley"
	OSMServiceRoad     OSMFeatureType = "service_road"
	OSMPath            OSMFeatureType = "path"
	OSMRailway         OSMFeatureType = "railway"
	OSMRailwayStation  OSMFeatureType = "railway_station"
	OSMAirport         OSMFeatureType = "airport"
	OSMPort            OSMFeatureType = "port"
	OSMIndustrialArea  OSMFeatureType = "industrial_area"
	OSMHospital        OSMFeatureType = "hospital"
	OSMUniversity      OSMFeatureType = "university"
	OSMEducation       OSMFeatureType = "education"
	OSMWaterway        OSMFeatureType = "waterway"
	OSMWaterBody       OSMFeatureType = "water_body"
	OSMWetland         OSMFeatureType = "wetland"
	OSMSpringWaterfall OSMFeatureType = "spring_waterfall"
	OSMCave            OSMFeatureType = "cave"
	OSMPeak            OSMFeatureType = "peak"
	OSMBeach           OSMFeatureType = "beach"
	OSMProtectedArea   OSMFeatureType = "protected_area"
	OSMMineralSite     OSMFeatureType = "mineral_site"
)

const (
	OSMGroupInfrastructure  = "infrastructure"
	OSMGroupNaturalResource = "natural_resource"

	OSMMeasurementCount     = "count"
	OSMMeasurementLengthKM  = "length_km"
	OSMMeasurementAreaKM2   = "area_km2"
	OSMMeasurementCountArea = "count_area"
)

type OSMLayerDefinition struct {
	Code           OSMFeatureType
	Group          string
	Name           string
	Geometry       string
	Measurement    string
	Color          string
	MinimumZoom    int
	DefaultVisible bool
}

type OSMBBox struct {
	MinLongitude float64
	MinLatitude  float64
	MaxLongitude float64
	MaxLatitude  float64
}

type OSMFeatureFilter struct {
	BoundarySetID int64
	AreaID        int64
	BBox          OSMBBox
	Zoom          int
	FeatureTypes  []string
	Tolerance     float64
	Limit         int32
}

type OSMAdminArea struct {
	ID         int64
	Code       string
	Name       string
	AdminLevel int16
}

type OSMFeature struct {
	ID             int64
	OSMType        string
	OSMID          int64
	FeatureType    string
	Subtype        string
	Name           string
	SourceSnapshot string
	Geometry       json.RawMessage
}

type OSMFeatureCollection struct {
	Features       []OSMFeature
	Count          int
	Truncated      bool
	SourceSnapshot string
	VisibleTypes   []string
}

type OSMFeatureDetail struct {
	OSMFeature
	Tags map[string]string
}

type OSMSummaryItem struct {
	FeatureType  string
	FeatureCount int64
	SourceSnapshot string
	LengthKM     *float64
	AreaKM2      *float64
}

type OSMSummary struct {
	AreaID     int64
	AreaCode   string
	AreaName   string
	AdminLevel int16
	Items      []OSMSummaryItem
	Snapshot   string
}
