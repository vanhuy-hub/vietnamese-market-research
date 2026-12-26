package response

type EnterpriseLocation struct {
	EnterpriseID int64 `json:"enterprise_id"`
	LocationID int64 `json:"location_id"`
	Name string `json:"name"`
	TaxCode string `json:"tax_code"`
	IndustryCode string `json:"industry_code"`
	IndustryName string `json:"industry_name"`
	IndustryGroup string `json:"industry_group"`
	EnterpriseStatus string `json:"enterprise_status"`
	Address string `json:"address"`
	LocationType string `json:"location_type"`
	WardID int64 `json:"ward_id"`
	WardCode string `json:"ward_code"`
	WardName string `json:"ward_name"`
	Longitude float64 `json:"longitude"`
	Latitude float64 `json:"latitude"`
	LocationAccuracy string `json:"location_accuracy"`
	VerificationStatus string `json:"verification_status"`
	LocationSource string `json:"location_source"`
	Source string `json:"source"`
	Sources []string `json:"sources"`
	SourceLabels []string `json:"source_labels"`
	GeocodedAt string `json:"geocoded_at"`
	ProductionStartYear string `json:"production_start_year"`
	EmployeesRaw string `json:"employees_raw"`
	SiteAreaRaw string `json:"site_area_raw"`
	Website string `json:"website"`
}

type EnterpriseDirectory struct {
    Locations []EnterpriseLocation `json:"locations"`
    Truncated bool `json:"truncated"`
}
