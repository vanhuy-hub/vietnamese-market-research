package domains

type BoundaryCoverage struct {
	BoundaryCode string `json:"boundary_code"`
	AdminLevel int16 `json:"admin_level"`
	AreaCount int64 `json:"area_count"`
	PolygonCount int64 `json:"polygon_count"`
	OSMLinkedAreaCount int64 `json:"osm_linked_area_count"`
}

type OSMProjection struct {
	BoundaryCode string `json:"boundary_code"`
	Available bool `json:"available"`
	ObservedAt string `json:"observed_at,omitempty"`
	SourceSnapshot string `json:"source_snapshot,omitempty"`
	LinkedAdminLevels []int16 `json:"linked_admin_levels,omitempty"`
	ProvinceLinkCount int64 `json:"province_link_count"`
	WardLinkCount int64 `json:"ward_link_count"`
}

type OSMSnapshotInfo struct {
	ID int64 `json:"id"`
	ObservedAt string `json:"observed_at"`
	SourceName string `json:"source_name"`
}

type HistoricalOSMFeature struct {
	OSMType string
	OSMID int64
	FeatureType string
	Subtype string
	Name string
}

type HistoricalOSMList struct {
	SnapshotID int64
	ObservedAt string
	SourceName string
	Available bool
	HasPolygon bool
	Truncated bool
	Features []HistoricalOSMFeature
}
