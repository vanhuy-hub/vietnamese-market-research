package assistant

import "app/internal/domains"

const (
	claimSectionNatural = "Tài nguyên thiên nhiên"
	claimSectionInfrastructure = "Cơ sở hạ tầng"
)

// Keep text intact for legacy clients and persisted chat history.
func sectionClaim(section, label, value, citation string) Claim {
	return Claim{
		Section: section, Label: label, Value: value,
		Text: label + ": " + value + ".", EvidenceIDs: []string{citation},
	}
}

func osmClaimSection(kind domains.OSMFeatureType) string {
	switch kind {
	case domains.OSMWaterway, domains.OSMWaterBody, domains.OSMWetland, domains.OSMSpringWaterfall,
		domains.OSMCave, domains.OSMPeak, domains.OSMBeach, domains.OSMProtectedArea, domains.OSMMineralSite:
		return claimSectionNatural
	default:
		return claimSectionInfrastructure
	}
}

func approximateMeasure(value float64, unit string) string {
	if value > 0 && formatIndicatorNumber(value) == "0" {
		return "dưới 0,01 " + unit
	}
	return "khoảng " + quantity(value, unit)
}