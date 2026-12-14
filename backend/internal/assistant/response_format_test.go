package assistant

import (
	"testing"

	"app/internal/assistant/tools"
	"app/internal/domains"
)

func TestQuantityPreservesPreciseMeasurementsAndUsesIntegerCounts(t *testing.T) {
	cases := []struct {
		unit string
		want string
	}{
		{" người ", "1.235 người"},
		{"cái", "1.235 cái"},
		{"Doanh nghiệp", "1.235 Doanh nghiệp"},
		{"hộ gia đình", "1.235 hộ gia đình"},
		{"người/km²", "1.234,57 người/km²"},
		{"nghìn người", "1.234,57 nghìn người"},
		{"km²", "1.234,57 km²"},
		{"%", "1.234,57 %"},
	}
	for _, c := range cases {
		if got := quantity(1234.5678, c.unit); got != c.want {
			t.Errorf("quantity(%q) = %q, want %q", c.unit, got, c.want)
		}
	}
}

func TestMarketCitationRetainsRawObservation(t *testing.T) {
	row := tools.AreaIndicatorObservation{Value: 1234.5678, Unit: "người/km²"}
	result := Result{}
	addMarketEvidence(&result, tools.MarketAreaReference{}, row)
	citation := result.Evidence[0]
	if citation.Observation.Value != row.Value || citation.DisplayValue != "1.234,57 người/km²" {
		t.Fatalf("citation lost precision or human-readable value: %+v", citation)
	}
}

func TestOSMSummarySeparatesResourceAndInfrastructureClaims(t *testing.T) {
	length, area := 17.111111, 0.003
	wantTypes := []string{string(domains.OSMWaterBody), string(domains.OSMMajorRoad)}
	out := formatOSMFacts(AreaContext{ID: 7, Name: "Quế Võ"}, wantTypes, domains.OSMSummary{Items: []domains.OSMSummaryItem{
		{FeatureType: string(domains.OSMWaterBody), FeatureCount: 42, AreaKM2: &area},
		{FeatureType: string(domains.OSMMajorRoad), FeatureCount: 2000, LengthKM: &length},
	}})
	if len(out.Claims) != 2 || len(out.Evidence) != 2 {
		t.Fatalf("expected two claims with distinct citations, got %+v", out)
	}
	claims := map[string]Claim{}
	for _, claim := range out.Claims {
		claims[claim.Section] = claim
	}
	if claims[claimSectionInfrastructure].Value != "2.000 đối tượng, khoảng 17,11 km" ||
		claims[claimSectionNatural].Value != "42 đối tượng, dưới 0,01 km²" {
		t.Fatalf("unexpected section values: %+v", claims)
	}
	if err := validateCitations(out.Claims, out.Evidence); err != nil {
		t.Fatalf("invalid claims: %v", err)
	}
}