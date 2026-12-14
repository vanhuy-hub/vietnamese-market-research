package domains

import "encoding/json"

// Prior imports kept universities and stations as first-level types; current
// imports store them as education/university and railway/station. This one map
// is also supplied to SQL so summary, list, detail and proximity agree.
var osmTypeRules = []struct {
	StoredType string `json:"stored_type"`
	Subtype    string `json:"subtype"`
	Canonical  string `json:"canonical"`
}{
	{"education", "university", string(OSMUniversity)},
	{"railway", "station", string(OSMRailwayStation)},
}

func OSMTypeRulesJSON() []byte {
	data, _ := json.Marshal(osmTypeRules) // statically typed strings cannot fail
	return data
}

func CanonicalOSMType(featureType, subtype string) string {
	for _, rule := range osmTypeRules {
		if rule.StoredType == featureType && rule.Subtype == subtype {
			return rule.Canonical
		}
	}
	return featureType
}

type OSMSpatialAnchor struct {
	AreaID, FeatureID int64
}

type OSMSpatialGeometry struct {
	Longitude, Latitude, AreaKM2, IntersectionAreaKM2 float64
	HasMembership bool
}

type OSMSpatialDistance struct {
	NearestMetres, RepresentativeMetres float64
}

type OSMSpatialItem struct {
	OSMFeature
	Measure float64
}

type OSMSpatialResults struct {
	Items []OSMSpatialItem
	Total, Measured int64
}