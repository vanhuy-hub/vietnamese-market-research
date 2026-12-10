package response

import "encoding/json"

type OSMLayerDefinition struct {
	Code           string `json:"code"`
	Group          string `json:"group"`
	Name           string `json:"name"`
	Geometry       string `json:"geometry"`
	Measurement    string `json:"measurement"`
	Color          string `json:"color"`
	MinimumZoom    int    `json:"minimum_zoom"`
	DefaultVisible bool   `json:"default_visible"`
}

type OSMFeatureProperties struct {
	FeatureType string `json:"feature_type"`
	Subtype     string `json:"subtype,omitempty"`
	Name        string `json:"name,omitempty"`
	OSMType     string `json:"osm_type"`
	OSMID       int64  `json:"osm_id"`
}

type OSMGeoJSONFeature struct {
	Type       string               `json:"type"`
	ID         int64                `json:"id"`
	Geometry   json.RawMessage      `json:"geometry"`
	Properties OSMFeatureProperties `json:"properties"`
}

type OSMFeatureCollectionMeta struct {
	Count          int      `json:"count"`
	Truncated      bool     `json:"truncated"`
	SourceSnapshot string   `json:"source_snapshot,omitempty"`
	VisibleTypes   []string `json:"visible_types"`
	Attribution    string   `json:"attribution"`
}

type OSMFeatureCollection struct {
	Type     string                   `json:"type"`
	Features []OSMGeoJSONFeature      `json:"features"`
	Meta     OSMFeatureCollectionMeta `json:"meta"`
}

type OSMFeatureDetail struct {
	ID             int64             `json:"id"`
	OSMType        string            `json:"osm_type"`
	OSMID          int64             `json:"osm_id"`
	FeatureType    string            `json:"feature_type"`
	Subtype        string            `json:"subtype,omitempty"`
	Name           string            `json:"name,omitempty"`
	Tags           map[string]string `json:"tags"`
	Geometry       json.RawMessage   `json:"geometry"`
	SourceSnapshot string            `json:"source_snapshot"`
	OSMURL         string            `json:"osm_url"`
}

type OSMSummaryItem struct {
	FeatureType  string   `json:"feature_type"`
	FeatureCount int64    `json:"feature_count"`
	LengthKM     *float64 `json:"length_km,omitempty"`
	AreaKM2      *float64 `json:"area_km2,omitempty"`
}

type OSMSummary struct {
	AreaID      int64            `json:"area_id"`
	AreaCode    string           `json:"area_code"`
	AreaName    string           `json:"area_name"`
	AdminLevel  int16            `json:"admin_level"`
	Items       []OSMSummaryItem `json:"items"`
	Snapshot    string           `json:"source_snapshot,omitempty"`
	Attribution string           `json:"attribution"`
}
