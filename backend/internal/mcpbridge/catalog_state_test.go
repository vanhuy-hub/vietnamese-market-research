package mcpbridge

import (
	"reflect"
	"testing"

	"app/internal/assistant"
	"app/internal/assistant/tools"
)

func TestIndependentMCPCatalogScoping(t *testing.T) {
	for _, tc := range []struct{ q, prior, want string }{
		{"Nên đầu tư kho logistics tại Bắc Ninh hay Hải Phòng?", "", "advisory"},
		{"Trách nghiệm trong Luật Bảo vệ môi trường", "advisory", "legal"},
		{"Dân số Hà Nội", "legal", "market"},
		{"Mã tỉnh Bắc Ninh sau sát nhập", "market", "geography"},
		{"Bệnh viện quanh sân bay Nội Bài", "", "osm"},
		{"Còn năm 2024?", "market", "market"},
		{"Nơi đó thì sao?", "unrecognized", "general"},
	} {
		got := chooseDomain(tc.q, tc.prior)
		if got != tc.want {
			t.Errorf("%q: got %s, want %s", tc.q, got, tc.want)
		}
		scope := toolsForDomain(got)
		if len(scope) > 22 || !scope["resolve_admin_area"] || scope["execute_sql"] {
			t.Errorf("%s: wrong bounded tools: %v", got, scope)
		}
		if got == "market" && scope["search_legal_evidence"] {
			t.Fatal("leaked legal tool into market")
		}
	}
}

func qaMetric(name string, year int16, value float64) assistant.Evidence {
	return assistant.Evidence{
		Area:        &tools.MarketAreaReference{Name: name, BoundaryCode: "current", AdminLevel: 1},
		Observation: &tools.AreaIndicatorObservation{IndicatorCode: "freight_volume", Year: year, Value: value, Unit: "tấn"},
	}
}

func TestIndependentMCPClaimGrounding(t *testing.T) {
	data := map[string]assistant.Evidence{
		"bn":  qaMetric("Bắc Ninh", 2025, 100.25),
		"hp":  qaMetric("Hải Phòng", 2025, 200.18),
		"old": qaMetric("Bắc Ninh", 2024, 99),
	}
	for _, tc := range []struct {
		text string
		ids  []string
		want bool
	}{
		{"Bắc Ninh đạt 100,25 tấn năm 2025", []string{"bn"}, true},
		{"Bắc Ninh đạt 100 tấn", []string{"bn"}, true},
		{"Bắc Ninh đạt 123,5 tấn", []string{"bn"}, false},
		{"Bắc Ninh đạt 100,25 tấn", []string{"missing"}, false},
		{"Bắc Ninh đạt 200,18 tấn", []string{"bn", "hp"}, false},
		{"Hải Phòng 200,18 tấn so với Bắc Ninh 99 tấn", []string{"hp", "old"}, false},
		{"Bắc Ninh đạt 200,18 tấn, Hải Phòng đạt 100,25 tấn", []string{"bn", "hp"}, false},
	} {
		if got := validateClaim(tc.text, tc.ids, data); got != tc.want {
			t.Errorf("%q: got %t, want %t", tc.text, got, tc.want)
		}
	}
}

func TestIndependentMCPScopeOnlyStoresUnambiguousEvidence(t *testing.T) {
	a, b := qaMetric("Bắc Ninh", 2025, 100), qaMetric("Hải Phòng", 2025, 200)
	b.Legal = &tools.LegalEvidenceOutput{DocumentNumber: "72/2020/QH14"}
	scope := verifiedScope([]assistant.Evidence{a, b, a})
	if scope.Year != 2025 || scope.BoundaryCode != "current" || scope.DocumentNumber != "72/2020/QH14" ||
		!reflect.DeepEqual(scope.Areas, []string{"Bắc Ninh", "Hải Phòng"}) ||
		!reflect.DeepEqual(scope.Indicators, []string{"freight_volume"}) {
		t.Fatalf("verified scope: %+v", scope)
	}
	b.Area.BoundaryCode = "old"
	b.Observation.Year = 2024
	a.Legal = &tools.LegalEvidenceOutput{DocumentNumber: "31/2024/QH15"}
	scope = verifiedScope([]assistant.Evidence{a, b})
	if scope.Year != 0 || scope.BoundaryCode != "" || scope.DocumentNumber != "" {
		t.Fatalf("mixed scope carried forward: %+v", scope)
	}
}
