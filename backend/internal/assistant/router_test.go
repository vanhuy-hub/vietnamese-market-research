package assistant

import (
	"context"
	"testing"

	"app/internal/domains"
)

func TestRouteQuestionAuto(t *testing.T) {
	cases := []struct {
		name, question string
		intent         Intent
		indicator      string
		year           int16
		boundary       string
		clarify        bool
	}{
		{name: "province after merger overrides selected historical boundary", question: "Mã tỉnh Bắc Ninh sau sát nhập?", intent: IntentGeographyLookup, boundary: boundaryAfter2025},
		{name: "unaccented province before merger", question: "ma tinh Bac Ninh truoc sap nhap", intent: IntentGeographyLookup, boundary: boundaryBefore2025},
		{name: "population", question: "Dân số Hà Nội năm 2025?", intent: IntentAreaSnapshot, indicator: "population", year: 2025, boundary: boundaryBefore2025},
		{name: "density", question: "Mật độ dân số Hà Nội là bao nhiêu?", intent: IntentAreaSnapshot, indicator: "population_density", boundary: boundaryBefore2025},
		{name: "law ignores map boundary", question: "Khi nào được điều chỉnh cục bộ quy hoạch tỉnh?", intent: IntentLegalLookup},
		{name: "unknown", question: "Xin chào", clarify: true},
		{name: "multiple years", question: "Dân số Hà Nội năm 2024 và 2025?", intent: IntentIndicatorSeries, indicator: "population", boundary: boundaryBefore2025},
		{name: "mixed question", question: "Quy hoạch và dân số Hà Nội?", clarify: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			route, clarification := routeQuestion(Request{Question: tc.question, BoundaryCode: boundaryBefore2025})
			if tc.clarify {
				if clarification == "" {
					t.Fatalf("want clarification, got %+v", route)
				}
				return
			}
			if clarification != "" || !route.Auto || route.Intent != tc.intent ||
				route.IndicatorCode != tc.indicator || route.Year != tc.year || route.BoundaryCode != tc.boundary {
				t.Fatalf("unexpected route: %+v, clarification: %q", route, clarification)
			}
		})
	}
}

func TestProvinceLookupUsesCatalog(t *testing.T) {
	tools := Toolset{ListProvinces: func(_ context.Context, boundary string) ([]domains.ProvinceSummary, error) {
		if boundary != boundaryAfter2025 {
			t.Fatalf("unexpected boundary: %q", boundary)
		}
		return []domains.ProvinceSummary{
			{ID: 1483, Name: "Bắc Ninh", Code: "24", FullName: "Tỉnh Bắc Ninh", AdminLevel: 1},
			{ID: 1, Name: "Hà Nội", Code: "01", FullName: "Thành phố Hà Nội", AdminLevel: 1},
		}, nil
	}}
	route, clarification := routeQuestion(Request{Question: "Ma tinh Bac Ninh sau sap nhap?"})
	if clarification != "" {
		t.Fatal(clarification)
	}
	result, err := tools.execute(t.Context(), route)
	if err != nil || result.Stop == nil || result.Stop.Status != "answered" ||
		len(result.Stop.Evidence) != 1 || result.Stop.Evidence[0].Area == nil ||
		result.Stop.Evidence[0].Area.Code != "24" {
		t.Fatalf("unexpected output: %+v, err=%v", result, err)
	}

	route.Question = "Hà Nội và Bắc Ninh"
	_, stop, err := tools.lookupProvince(t.Context(), route)
	if err != nil || stop == nil || stop.Status != "needs_clarification" || len(stop.Areas) != 2 {
		t.Fatalf("want two choices, got %+v, err=%v", stop, err)
	}
}
