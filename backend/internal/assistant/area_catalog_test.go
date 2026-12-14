package assistant

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"app/internal/assistant/tools"
	"app/internal/domains"
	dbgen "app/internal/platform/database/sqlc"
)

type catalogScopeFixture struct {
	yearParams dbgen.ListAssistantIndicatorYearsParams
	catalogAreaID int64
}

func (f *catalogScopeFixture) ListAssistantIndicatorYears(_ context.Context, p dbgen.ListAssistantIndicatorYearsParams) ([]dbgen.ListAssistantIndicatorYearsRow, error) {
	f.yearParams = p
	return []dbgen.ListAssistantIndicatorYearsRow{
		{AreaID:301, Code:"population", PeriodYear:2024},
		{AreaID:24, Code:"population", PeriodYear:2025},
	}, nil
}

func (f *catalogScopeFixture) ListAvailableIndicators(_ context.Context, areaID int64, _ string) (domains.AvailableIndicatorsResult, error) {
	f.catalogAreaID = areaID
	return domains.AvailableIndicatorsResult{
		Indicators: []domains.MarketIndicator{{Code:"population", Name:"Dân số", DefaultUnit:"người"}},
	}, nil
}

func TestAreaCatalogDoesNotUseProvince(t *testing.T) {
	f := &catalogScopeFixture{}
	catalog, err := tools.NewListAvailableIndicatorsTool(f)
	if err != nil { t.Fatal(err) }
	set := Toolset{ResolveIndicator:&tools.ResolveIndicatorTool{Catalog:catalog}, IndicatorYears:f}
	ward := AreaContext{ID:301, Name:"Võ Cường", AdminLevel:3, ParentID:24, ParentName:"Bắc Ninh"}
	state := &MarketContext{}
	out, err := set.answerAreaCatalog(t.Context(), Route{Request:Request{Intent:IntentIndicatorAvailableYears, IndicatorCode:"population"}}, ward, state)
	if err != nil || !reflect.DeepEqual(f.yearParams.AreaIds, []int64{301}) ||
		!reflect.DeepEqual(f.yearParams.IndicatorCodes, []string{"population"}) ||
		!reflect.DeepEqual(out.Years, []int16{2024}) {
		t.Fatalf("wrong years or query scope: %+v, %+v, %v", out, f.yearParams, err)
	}
	out, err = set.answerAreaCatalog(t.Context(), Route{Request:Request{Intent:IntentIndicatorCatalog}}, ward, state)
	if err != nil || out.Status != "answered" || f.catalogAreaID != 301 ||
		len(out.Claims) != 1 || !strings.Contains(out.Claims[0].Text,"Dân số") {
		t.Fatalf("wrong catalog or scope: %+v, %d, %v", out, f.catalogAreaID, err)
	}
}
