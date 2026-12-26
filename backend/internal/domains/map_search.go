package domains

import "encoding/json"

// MapSearchScope is resolved by the database, never trusted from coordinates
// or administrative names supplied by the browser.
type MapSearchScope struct {
	AreaID int64 `json:"area_id"`
	BoundaryCode string `json:"boundary_code"`
	Code string `json:"code"`
	Name string `json:"name"`
	FullName string `json:"full_name"`
	ProvinceCode string `json:"province_code"`
	ProvinceName string `json:"province_name"`
	WardName string `json:"ward_name"`
	AdminLevel int32 `json:"admin_level"`
}

type MapSearchSuggestion struct {
	Kind string `json:"kind"`
	Label string `json:"label"`
	Subtitle string `json:"subtitle"`
	AreaID int64 `json:"area_id,omitempty"`
	Token string `json:"token,omitempty"`
 ProviderAdminAddress string `json:"-"`
 ProviderPOI bool `json:"-"`
 ProviderEntryPoints int `json:"-"`
}

type MapSearchSuggestions struct {
	Items []MapSearchSuggestion `json:"items"`
	PlaceAvailable bool `json:"place_available"`
}

type MapSearchResult struct {
	Kind string `json:"kind"`
	Label string `json:"label"`
	Subtitle string `json:"subtitle"`
	Geometry json.RawMessage `json:"geometry"`
	BBox []float64 `json:"bbox,omitempty"`
}
