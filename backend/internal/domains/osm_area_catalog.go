package domains

type AreaOSMFeatureFilter struct {
	BoundarySetID int64
	AreaID int64
	FeatureTypes []string
	SearchName string
	NamedOnly bool
	Limit int32
	Offset int32
}

type AreaOSMWard struct {
	ID int64
	FullName string
}

type AreaOSMFeatureList struct {
	Features []OSMFeature
	Total int64
}
