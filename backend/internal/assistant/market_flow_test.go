package assistant

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"app/internal/assistant/tools"
	"app/internal/domains"
	dbgen "app/internal/platform/database/sqlc"
)

func TestMarketRoutingExamples(t *testing.T) {
	tests:=[]struct{question string; intent Intent}{
		{"Điểm hoạt động logistics Bắc Ninh",IntentAreaSnapshot},
		{"Khối lượng hàng hóa vận chuyển Bắc Ninh",IntentAreaSnapshot},
		{"Dân số Hà Nội 2024",IntentAreaSnapshot},
		{"Dân số Hà Nội từ năm 2020 đến 2024",IntentIndicatorSeries},
		{"So sánh dân số Hà Nội và TP.HCM",IntentIndicatorComparison},
		{"Có bao nhiêu trường đại học Hà Nội?",IntentOSMFact},
		{"Hà Nội có bao nhiêu cảng?",IntentOSMFact},
		{"Mạng lưới kết nối và tiện ích công cộng Hà Nội",IntentAreaProfile},
		{"Đặc điểm kinh tế và hoạt động thị trường Hà Nội",IntentAreaProfile},
		{"Điều kiện tự nhiên Bắc Ninh",IntentAreaProfile},
		{"Sông hồ tại Bắc Ninh",IntentOSMFact},
	}
	for _,tt:=range tests {
		route,prompt:=routeQuestion(Request{Question:tt.question})
		if prompt!="" || route.Intent!=tt.intent { t.Errorf("%q: got %q, %q; want %q",tt.question,route.Intent,prompt,tt.intent) }
	}
	route,prompt:=routeQuestion(Request{Question:"Dân số Hà Nội 2020–2024"})
	if prompt!="" || route.FromYear!=2020 || route.ToYear!=2024 { t.Fatalf("range: %+v, %q",route,prompt) }
}

type marketTestReader struct{}
func (marketTestReader) ListAssistantIndicatorAliases(context.Context)([]dbgen.ListAssistantIndicatorAliasesRow,error) {
	return []dbgen.ListAssistantIndicatorAliasesRow{{Code:"logistics_activity_score",NormalizedAlias:"diem hoat dong logistics"}},nil
}

func (marketTestReader) ListAssistantIndicatorYears(context.Context,dbgen.ListAssistantIndicatorYearsParams)([]dbgen.ListAssistantIndicatorYearsRow,error) {
	return []dbgen.ListAssistantIndicatorYearsRow{{AreaID:24,Code:"logistics_activity_score",PeriodYear:2024}},nil
}

func (marketTestReader) GetAreaIndicators(_ context.Context,areaID int64,year int16)(domains.AreaIndicatorOverview,error) {
	return domains.AreaIndicatorOverview{
		Area:domains.MarketArea{ID:areaID,Name:"Bắc Ninh"},Year:year,
		Indicators:[]domains.AreaIndicator{
			{IndicatorCode:"logistics_activity_score",IndicatorName:"Điểm hoạt động logistics",PeriodYear:year,Value:2.5,Unit:"điểm"},
		},
	},nil
}

func TestMarketPendingAndLatestIndicatorYear(t *testing.T) {
	reader:=marketTestReader{}
	indicator,err:=tools.NewGetAreaIndicatorsTool(reader)
	if err!=nil { t.Fatal(err) }
	s:=Service{tools:Toolset{
		ListProvinces:func(context.Context,string)([]domains.ProvinceSummary,error){
			return []domains.ProvinceSummary{{ID:24,AdminLevel:1,Name:"Bắc Ninh",FullName:"Tỉnh Bắc Ninh"}},nil
		},
		ResolveIndicator:&tools.ResolveIndicatorTool{Aliases:reader},
		IndicatorYears:reader,GetAreaIndicators:indicator,
	}}
	out,state,err:=s.AnswerTurn(t.Context(),Request{Question:"Điểm hoạt động logistics"},ConversationState{})
	if err!=nil || out.Status!="needs_clarification" || state.Pending==nil || state.Pending.IndicatorQuery!="Điểm hoạt động logistics" {
		t.Fatalf("pending: %+v, %+v, %v",out,state,err)
	}
	out,state,err=s.AnswerTurn(t.Context(),Request{Question:"Bắc Ninh"},state)
	if err!=nil || out.Status!="answered" || len(out.Claims)!=1 || !strings.Contains(out.Claims[0].Text,"2024: 2,5 điểm") {
		t.Fatalf("resolved: %+v, %+v, %v",out,state,err)
	}
	if state.SchemaVersion!=conversationSchemaVersion || state.Market==nil || state.Market.Year!=2024 { t.Fatalf("state: %+v",state) }
}

func TestAreaAliasesAndOldState(t *testing.T) {
	s:=Service{tools:Toolset{ListProvinces:func(context.Context,string)([]domains.ProvinceSummary,error){
		return []domains.ProvinceSummary{
			{ID:1,AdminLevel:1,Name:"Hà Nội",FullName:"Thành phố Hà Nội"},
			{ID:79,AdminLevel:1,Name:"Hồ Chí Minh",FullName:"Thành phố Hồ Chí Minh"},
		},nil
	}}}
	route,_:=routeQuestion(Request{Question:"So sánh dân số Hà Nội và TP.HCM"})
	areas,err:=s.tools.findMarketAreas(t.Context(),route)
	if err!=nil || len(areas)!=2 || areas[0].ID!=1 || areas[1].ID!=79 { t.Fatalf("areas: %+v, %v",areas,err) }
	state:=versionState(ConversationState{LastIntent:IntentAreaSnapshot,Area:&AreaContext{Name:"Hà Nội"},Market:&MarketContext{IndicatorCode:"population",Year:2024}})
	next,err:=s.marketFollowUp(t.Context(),Request{Question:"Còn TP.HCM?"},state)
	if err!=nil || next.AreaName!="Hồ Chí Minh" || next.IndicatorCode!="population" || next.Year!=2024 { t.Fatalf("follow-up: %+v, %v",next,err) }
	next,err=s.marketFollowUp(t.Context(),Request{Question:"So với TP.HCM?"},state)
	if err!=nil || next.MarketHint!=IntentIndicatorComparison || len(next.AreaNames)!=2 || next.Year!=0 { t.Fatalf("compare follow-up: %+v, %v",next,err) }
}

func TestComparisonOnlyUsesMatchingDimensions(t *testing.T) {
	sets:=[]tools.GetAreaIndicatorsOutput{
		{Area:tools.MarketAreaReference{Name:"A"},Observations:[]tools.AreaIndicatorObservation{{IndicatorCode:"population",IndicatorName:"Dân số",Year:2024,Value:2000,Unit:"người",Dimensions:json.RawMessage(`{"gender":"female"}`)}}},
		{Area:tools.MarketAreaReference{Name:"B"},Observations:[]tools.AreaIndicatorObservation{{IndicatorCode:"population",IndicatorName:"Dân số",Year:2024,Value:1000,Unit:"người",Dimensions:json.RawMessage(`{"gender":"male"}`)}}},
	}
	if out:=comparisonAnswer("population",2024,sets);out.Status!="insufficient_evidence" { t.Fatalf("noncomparable: %+v",out) }
	sets[1].Observations[0].Dimensions=json.RawMessage(`{"gender":"female"}`)
	if out:=comparisonAnswer("population",2024,sets);out.Status!="answered" || len(out.Claims)!=1 || !strings.Contains(out.Claims[0].Text,"1.000 người") { t.Fatalf("comparable: %+v",out) }
	areas:=[]AreaContext{{ID:1},{ID:2}}
	years:=indicatorYears{1:{"population":{2025,2024}},2:{"population":{2024,2023}}}
	if got:=latestCommonYear(areas,years,"population");got!=2024 { t.Fatalf("common year: %d",got) }
	years[2]["population"]=[]int16{2023}
	if got:=latestCommonYear(areas,years,"population");got!=0 { t.Fatalf("non-overlap: %d",got) }
}

func TestSeriesKeepsGroupsAndMissingYears(t *testing.T) {
	out:=tools.GetIndicatorSeriesOutput{
		Area:tools.MarketAreaReference{Name:"Hà Nội"},Indicator:tools.IndicatorDefinitionOutput{Code:"population",Name:"Dân số"},
		FromYear:2020,ToYear:2024,
		Series:[]tools.IndicatorSeriesGroupOutput{
			{Unit:"người",Dimensions:json.RawMessage(`{"gender":"a"}`),Points:[]tools.IndicatorSeriesPointOutput{{Year:2020,Value:2000},{Year:2024,Value:2300}}},
			{Unit:"người",Dimensions:json.RawMessage(`{"gender":"b"}`),Points:[]tools.IndicatorSeriesPointOutput{{Year:2024,Value:1200}}},
		},
	}
	got:=seriesAnswer(out)
	if got.Status!="answered" || len(got.Claims)!=2 || len(got.Evidence)!=3 {
		t.Fatalf("groups: %+v",got)
	}
	if !strings.Contains(got.Claims[0].Text,"+300 người") || strings.Contains(got.Claims[0].Text,"2021:") ||
		!strings.Contains(got.Claims[0].Text,"Chỉ liệt kê những năm có dữ liệu") || strings.Contains(got.Claims[1].Text,"Thay đổi") {
		t.Fatalf("unexpected series claims: %+v",got.Claims)
	}
}

func TestOSMMissingIsNotZero(t *testing.T) {
	area:=AreaContext{Name:"Hà Nội"}
	types:=[]string{"university"}
	data:=domains.OSMSummary{Items:[]domains.OSMSummaryItem{{FeatureType:"university"}}}
	if out:=formatOSMFacts(area,types,data);out.Status!="insufficient_evidence" || len(out.Claims)>0 { t.Fatalf("missing: %+v",out) }
	data.Items[0].FeatureCount=12
	data.Items[0].SourceSnapshot="2026-11-01"
	if out:=formatOSMFacts(area,types,data);out.Status!="answered" || len(out.Evidence)!=1 || out.Evidence[0].OSM.Snapshot!="2026-11-01" {
		t.Fatalf("positive: %+v",out)
	}
}
