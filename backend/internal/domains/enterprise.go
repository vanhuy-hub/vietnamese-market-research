package domains

import (
    "context"
    "errors"
)

var ErrEnterpriseAreaNotFound = errors.New("enterprise directory area not found")

// EnterpriseLocation is a public projection; never return the source raw JSON.
type EnterpriseLocation struct {
	EnterpriseID int64
	LocationID int64
	Name string
	TaxCode string
	IndustryCode string
	IndustryName string
	IndustryGroup string
	EnterpriseStatus string
	Address string
	LocationType string
	WardID int64
	WardCode string
	WardName string
	Longitude float64
	Latitude float64
	LocationAccuracy string
	VerificationStatus string
	LocationSource string
	Source string
	Sources []string
	SourceLabels []string
	GeocodedAt string
	ProductionStartYear string
	EmployeesRaw string
	SiteAreaRaw string
	Website string
}

type EnterpriseDirectoryRepository interface {
    ValidateArea(ctx context.Context, areaID int64, boundaryCode string) error
    ListLocations(ctx context.Context, areaID int64, boundaryCode string, limit int32) ([]EnterpriseLocation, error)
}

type EnterpriseDirectory struct {
    Locations []EnterpriseLocation
    Truncated bool
}
