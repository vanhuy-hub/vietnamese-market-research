package assistant

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"app/internal/assistant/tools"
)

func (t Toolset) answerAreaCatalog(ctx context.Context, route Route, area AreaContext, state *MarketContext) (Result, error) {
	if t.ResolveIndicator == nil || t.ResolveIndicator.Catalog == nil {
		return Result{}, fmt.Errorf("thiếu công cụ danh mục chỉ tiêu")
	}
	if route.Intent == IntentIndicatorCatalog {
		catalog, err := t.ResolveIndicator.Catalog.Execute(ctx, tools.ListAvailableIndicatorsInput{AreaID: area.ID})
		if err != nil { return Result{}, err }
		if len(catalog.Indicators) == 0 {
			return Result{Status: "insufficient_evidence", Message: areaLabel(area) + ": chưa có chỉ tiêu thống kê trong kho."}, nil
		}
		items := catalog.Indicators
		sort.SliceStable(items, func(i,j int) bool {
			if items[i].Domain != items[j].Domain { return items[i].Domain < items[j].Domain }
			return items[i].Name < items[j].Name
		})
		result := Result{Status: "answered", Message: fmt.Sprintf("%s có %d chỉ tiêu trong kho.", areaLabel(area), len(items))}
		for i, item := range items[:min(20,len(items))] {
			id := fmt.Sprintf("C%d", i+1)
			label := item.Name
			if item.DefaultUnit != "" { label += " · " + item.DefaultUnit }
			result.Evidence = append(result.Evidence, Evidence{ID:id, Kind:"catalog", CatalogText:"Danh mục chỉ tiêu · "+areaLabel(area)+" · "+item.Code})
			result.Claims = append(result.Claims, Claim{Text:label, EvidenceIDs:[]string{id}})
		}
		if len(items) > 20 { result.Message += " Hiển thị 20 chỉ tiêu đầu." }
		return result, nil
	}

	code := route.IndicatorCode
	name := code
	if code == "" && len(route.IndicatorCodes) == 1 { code, name = route.IndicatorCodes[0], route.IndicatorCodes[0] }
	query := route.IndicatorQuery
	if query == "" { query = route.Question }
	if code == "" {
		terms, err := t.ResolveIndicator.Terms(ctx)
		if err != nil { return Result{}, err }
		codes := tools.MatchTerms(terms, query)
		if len(codes) == 1 { code, name = codes[0], codes[0] }
	}
	if code == "" {
		items, err := t.ResolveIndicator.Execute(ctx, area.ID, query)
		if err != nil { return Result{}, err }
		if len(items) == 1 { code, name = items[0].Code, items[0].Name }
	}
	if code == "" {
		return pendingMarket(route, "indicator", "Bạn muốn xem năm dữ liệu của chỉ tiêu nào?", []AreaContext{area}), nil
	}
	state.IndicatorCode, state.IndicatorCodes = code, []string{code}
	years, err := t.getIndicatorYears(ctx, []AreaContext{area}, []string{code}, 0)
	if err != nil { return Result{}, err }
	available := years[area.ID][code]
	if len(available) == 0 { return noIndicatorAtArea(area), nil }
	if name == code && t.Definition != nil {
		out, err := t.Definition.Execute(ctx, tools.GetIndicatorDefinitionInput{IndicatorCode:code})
		if err != nil { return Result{}, err }
		if out.Indicator.Name != "" { name = out.Indicator.Name }
	}
	sort.Slice(available, func(i,j int) bool { return available[i] > available[j] })
	labels := make([]string,0,len(available))
	for _, y := range available { labels = append(labels,strconv.Itoa(int(y))) }
	return Result{
		Status:"answered", Message:areaLabel(area)+" · "+name, Years:available,
		Evidence:[]Evidence{{ID:"C1", Kind:"catalog", CatalogText:"Năm có dữ liệu của "+name+" · "+areaLabel(area)}},
		Claims:[]Claim{{Text:"Có dữ liệu các năm: "+strings.Join(labels,", ")+".", EvidenceIDs:[]string{"C1"}}},
	},nil
}
