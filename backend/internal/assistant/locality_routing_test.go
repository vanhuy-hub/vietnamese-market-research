package assistant

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"app/internal/assistant/tools"
	"app/internal/domains"
	dbgen "app/internal/platform/database/sqlc"
)

func localityRoutingFixture() Toolset {
	return Toolset{Wards: fixtureWards{}, ListProvinces: func(context.Context,string)([]domains.ProvinceSummary,error){
		return []domains.ProvinceSummary{
			{ID:1,Name:"Bắc Ninh",FullName:"Tỉnh Bắc Ninh",AdminLevel:1},
			{ID:2,Name:"Hà Nội",FullName:"Thành phố Hà Nội",AdminLevel:1},
		},nil
	}}
}

func TestWardLocationSlotWithoutPrefix(t *testing.T) {
	s:=Service{tools:localityRoutingFixture()}
	for _,q:=range []string{"Phường Võ Cường, Bắc Ninh","Võ Cường, Bắc Ninh"}{
		next,filled,err:=s.completeMarketPending(t.Context(),Request{Question:q},&PendingClarification{
			Kind:"area",MarketIntent:IntentAreaProfile,OriginalQuestion:"Điều kiện cơ sở hạ tầng",
		})
		if err!=nil || !filled || len(next.AreaNames)!=1 || next.AreaNames[0]!="Phường Võ Cường, Bắc Ninh" {
			t.Fatalf("%q: %+v %t %v",q,next,filled,err)
		}
	}
	got,err:=s.tools.findMarketAreas(t.Context(),Route{Request:Request{AreaName:"Võ Cường"}})
	if err!=nil || len(got)!=2{t.Fatalf("bare ambiguous ward: %+v %v",got,err)}
	got,err=s.tools.findMarketAreas(t.Context(),Route{Request:Request{Question:"Dân số phường Võ Cường, Bắc Ninh"}})
	if err!=nil || len(got)!=1 || got[0].ID!=10 {t.Fatalf("inferred parent: %+v %v",got,err)}
	if got:=areaQuery(AreaContext{Name:"Võ Cường",FullName:"Phường Võ Cường",AdminType:"ward",AdminLevel:3,ParentName:"Hà Nội"});got!="Phường Võ Cường, Hà Nội"{
		t.Fatalf("municipality label: %s",got)
	}
}

func TestWardNewTopicAfterOSM(t *testing.T) {
	s:=Service{tools:localityRoutingFixture()}
	prior:=ConversationState{LastIntent:IntentOSMFeatureList,Market:&MarketContext{
		Areas:[]AreaContext{{ID:10,AdminLevel:3,AdminType:"ward",Name:"Võ Cường",FullName:"Phường Võ Cường",ParentName:"Bắc Ninh",ParentID:1}},
		OSMFeatureTypes:[]string{"industrial_area"},FeatureIDs:[]int64{40},Year:2024,IndicatorCode:"population",
	}}
	for _,tt:=range []struct{question string; intent Intent; inherited bool}{
		{"Diện tích phường Võ Cường, Bắc Ninh",IntentAreaSnapshot,false},
		{"Diện tích",IntentAreaSnapshot,true},
		{"Điều kiện cơ sở hạ tầng",IntentAreaProfile,true},
		{"Có những chỉ tiêu nào?",IntentIndicatorCatalog,true},
		{"Dân số có dữ liệu năm nào?",IntentIndicatorAvailableYears,true},
		{"Tiếp giáp những phường nào?",IntentLocalityNeighbors,true},
		{"Tổng quan phường Võ Cường",IntentLocalityOverview,false},
		{"So sánh diện tích Bắc Ninh và Hà Nội",IntentIndicatorComparison,false},
	}{
		next,err:=s.marketFollowUp(t.Context(),Request{Question:tt.question},prior)
		if err!=nil {t.Fatalf("%q: %v",tt.question,err)}
		route,prompt:=routeQuestion(next)
		if prompt!="" || route.Intent!=tt.intent || (next.AreaName!="")!=tt.inherited ||
			len(next.OSMFeatureTypes)>0 || next.Year!=0 || next.IndicatorCode!="" {
			t.Fatalf("%q: %+v, %s",tt.question,route,prompt)
		}
	}
}

type namedRankingFixture struct{}

func (namedRankingFixture) ListRankings(context.Context,string,int16,string,string,int32,int32)(domains.MarketRankingResult,error){
	return domains.MarketRankingResult{},fmt.Errorf("named province must not hit the leaderboard")
}

func (namedRankingFixture) ListRankingsScoped(_ context.Context,code string,year int16,_,_ string,limit,_ int32,level int16,parent,target int64)(domains.MarketRankingResult,error){
	if code!="area_km2" || year!=2024 || limit!=1 || level!=1 || parent!=0 || target!=1 {
		return domains.MarketRankingResult{},fmt.Errorf("wrong ranking scope: %q %d %d %d %d %d",code,year,limit,level,parent,target)
	}
	return domains.MarketRankingResult{
		Total:34,Year:2024,Indicator:domains.MarketIndicator{Name:"Diện tích"},
		Items:[]domains.MarketRankingItem{{Rank:24,AreaID:1,Name:"Bắc Ninh",Value:4700,Unit:"km²"}},
	},nil
}

func (namedRankingFixture) ListAssistantIndicatorCoverage(context.Context,dbgen.ListAssistantIndicatorCoverageParams)([]dbgen.ListAssistantIndicatorCoverageRow,error){
	return []dbgen.ListAssistantIndicatorCoverageRow{{AdminLevel:1,PeriodYear:2025,AreaCount:34},{AdminLevel:1,PeriodYear:2024,AreaCount:34}},nil
}

func (namedRankingFixture) ListAssistantIndicatorYears(context.Context,dbgen.ListAssistantIndicatorYearsParams)([]dbgen.ListAssistantIndicatorYearsRow,error){
	return []dbgen.ListAssistantIndicatorYearsRow{{AreaID:1,Code:"area_km2",PeriodYear:2024}},nil
}

func TestNamedProvinceRankingReturnsItsPosition(t *testing.T) {
	toolset:=localityRoutingFixture()
	fixture:=namedRankingFixture{}
	var err error
	toolset.Rankings,err=tools.NewListAreaRankingsTool(fixture)
	if err!=nil{t.Fatal(err)}
	toolset.Coverage,toolset.IndicatorYears=fixture,fixture
	route,prompt:=routeQuestion(Request{Question:"Xếp hạng diện tích tỉnh Bắc Ninh",IndicatorCode:"area_km2"})
	if prompt!="" || route.Intent!=IntentIndicatorRanking {t.Fatalf("routing: %+v %s",route,prompt)}
	result,err:=toolset.executeMarketScope(t.Context(),route)
	if err!=nil || result.Status!="answered" || len(result.Claims)!=1 || !strings.Contains(result.Claims[0].Text,"Hạng 24/34: Tỉnh Bắc Ninh") {
		t.Fatalf("named ranking: %+v %v",result,err)
	}
}
