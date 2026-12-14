package assistant

import (
	"context"
	"strings"
	"testing"

	"app/internal/domains"
)

func TestTemporalScopesSeparateBoundaryDataAndYear(t *testing.T){
	for _,tt:=range []struct{q,code,boundaryDate,dataDate string;intent Intent;year int16}{
		{"Dân số Hà Nội năm 2024",boundaryAfter2025,"","",IntentAreaSnapshot,2024},
		{"Dân số Hà Nội năm 2024 theo địa giới năm 2025",boundaryAfter2025,"2025-12-31","",IntentAreaSnapshot,2024},
		{"Các bệnh viện ở Hà Nội trước sáp nhập",boundaryBefore2025,"","",IntentOSMFeatureList,0},
		{"Các bệnh viện ở Hà Nội theo OpenStreetMap năm 2024",boundaryAfter2025,"","2024-12-31",IntentOSMFeatureList,0},
		{"Các bệnh viện ở Hà Nội ngày 31/12/2024 theo địa giới ngày 01/07/2025",boundaryAfter2025,"2025-07-01","2024-12-31",IntentOSMFeatureList,0},
		{"So sánh hạ tầng Bắc Ninh trước và sau sáp nhập",boundaryAfter2025,"","",IntentAreaVersionsComparison,0},
		{"Độ phủ địa giới trước sáp nhập cấp xã",boundaryBefore2025,"","",IntentBoundaryCoverage,0},
	}{
		route,prompt:=routeQuestion(Request{Question:tt.q,BoundaryCode:boundaryAfter2025})
		if prompt!="" || route.Intent!=tt.intent || route.Year!=tt.year || route.TemporalScope==nil ||
			route.TemporalScope.BoundaryCode!=tt.code || route.TemporalScope.BoundaryAsOf!=tt.boundaryDate ||
			route.TemporalScope.DataAsOf!=tt.dataDate {
			t.Fatalf("%s: %+v scope=%+v prompt=%s",tt.q,route,route.TemporalScope,prompt)
		}
	}
	for _,q:=range []string{"Các bệnh viện ở Hà Nội năm ngoái","Các bệnh viện ở Hà Nội ngày 30/02/2024","Các bệnh viện Hà Nội năm 2023 và 2024"}{
		if _,prompt:=routeQuestion(Request{Question:q});prompt==""{t.Fatalf("ambiguous or invalid date silently accepted: %s",q)}
	}
}

func TestTemporalArchiveNeverFallsBackToLive(t *testing.T){
	var calls int
	toolset:=Toolset{
		ListProvinces:func(_ context.Context,code string)([]domains.ProvinceSummary,error){
			if code!=boundaryBefore2025{t.Fatalf("expected old polygons: %s",code)}
			return []domains.ProvinceSummary{{ID:10,Name:"Hà Nội",AdminLevel:1}},nil
		},
		HistoricalOSM:func(_ context.Context,area int64,code,day string,id int64,kinds []string)(domains.HistoricalOSMList,error){
			calls++
			if area!=10 || code!=boundaryBefore2025 || day!="2024-12-31" || id!=0 || len(kinds)!=1{
				t.Fatalf("scope leaked: %d %s %s %d %v",area,code,day,id,kinds)
			}
			return domains.HistoricalOSMList{Available:true,HasPolygon:true,SnapshotID:42,ObservedAt:"2024-11-02",Truncated:true,
				Features:[]domains.HistoricalOSMFeature{{OSMType:"node",OSMID:123,FeatureType:"hospital",Name:"Bệnh viện thử nghiệm"}},
			},nil
		},
	}
	s:=Service{tools:toolset}
	req:=Request{Question:"Các bệnh viện ở Hà Nội năm 2024 trước sáp nhập"}
	answer,err:=s.Answer(t.Context(),req)
	if err!=nil || answer.Status!="answered" || answer.TemporalScope==nil || answer.TemporalScope.SnapshotID!=42 ||
		!strings.Contains(answer.Message,"2024-11-02") || !strings.Contains(answer.Message,"có giới hạn") ||
		len(answer.Evidence)!=1 || answer.Evidence[0].OSM.FeatureID!=0 || calls!=1{
		t.Fatalf("archive result: %+v %v",answer,err)
	}
	toolset.HistoricalOSM=func(context.Context,int64,string,string,int64,[]string)(domains.HistoricalOSMList,error){
		return domains.HistoricalOSMList{Available:true,HasPolygon:true,SnapshotID:99,ObservedAt:"2025-01-01"},nil
	}
	s.tools=toolset
	answer,err=s.Answer(t.Context(),req)
	if err!=nil || answer.Status!="insufficient_evidence" || len(answer.Evidence)!=0{
		t.Fatalf("future snapshot must not be used: %+v %v",answer,err)
	}
	answer,err=s.Answer(t.Context(),Request{Question:"Bệnh viện gần nhất với Hà Nội năm 2024 trước sáp nhập"})
	if err!=nil || answer.Status!="insufficient_evidence" || len(answer.Evidence)!=0{
		t.Fatalf("dated spatial request must not go to current spatial tool: %+v %v",answer,err)
	}
}

func TestTemporalFollowUpAndResetReResolveNames(t *testing.T){
	s:=Service{tools:Toolset{ListProvinces:func(_ context.Context,code string)([]domains.ProvinceSummary,error){
		if code!=boundaryBefore2025{t.Fatalf("follow-up lost historical boundary: %q",code)}
		return []domains.ProvinceSummary{{ID:20,Name:"Bắc Giang",AdminLevel:1}},nil
	}}}
	state:=ConversationState{LastIntent:IntentOSMFeatureList,
		TemporalScope:&TemporalScope{BoundaryCode:boundaryBefore2025,BoundaryAsOf:"2024-03-01",DataAsOf:"2024-12-31",SnapshotID:42},
		Market:&MarketContext{OSMFeatureTypes:[]string{"hospital"},Areas:[]AreaContext{{ID:10,Name:"Hà Nội",AdminLevel:1,BoundaryCode:boundaryBefore2025}}},
	}
	next:=inheritTemporalContext(Request{Question:"Còn Bắc Giang?",BoundaryCode:boundaryAfter2025},state)
	next,err:=s.marketFollowUp(t.Context(),next,state)
	if err!=nil || next.AreaName!="Bắc Giang" || next.MarketHint!=IntentOSMFeatureList || next.TemporalScope==nil ||
		next.TemporalScope.SnapshotID!=42 || next.TemporalScope.BoundaryCode!=boundaryBefore2025 {
		t.Fatalf("lost scope: %+v %v",next,err)
	}
	reset,ok:=currentTemporalRequest(Request{Question:"Hiện nay thì sao?",BoundaryCode:boundaryBefore2025,TemporalScope:state.TemporalScope},state)
	if !ok || reset.AreaName!="Hà Nội" || reset.BoundaryCode!="" || reset.TemporalScope!=nil || reset.FeatureID!=0 {
		t.Fatalf("reset reused historic selectors: %+v %v",reset,ok)
	}
	state.Market.Areas[0].AdminLevel=3
	if _,ok=currentTemporalRequest(Request{Question:"Hiện nay thì sao?"},state);ok{
		t.Fatal("an old ward must be chosen again under the new geography")
	}
}

func TestTemporalBoundaryAtDateAndHistoricalLegalNeedDate(t *testing.T){
	toolset:=Toolset{ResolveBoundaryAtDate:func(_ context.Context,date string)(domains.BoundarySet,error){
		if date!="2024-12-31"{t.Fatalf("wrong boundary date: %s",date)}
		return domains.BoundarySet{Code:boundaryBefore2025},nil
	}}
	route,prompt:=routeQuestion(Request{Question:"Dân số Hà Nội năm 2025 theo địa giới năm 2024"})
	if prompt!=""{t.Fatal(prompt)}
	got,stop,err:=toolset.selectTemporalBoundary(t.Context(),route)
	if err!=nil || stop!=nil || got.BoundaryCode!=boundaryBefore2025 || got.Year!=2025{
		t.Fatalf("geography date must not replace indicator year: %+v %+v %v",got,stop,err)
	}
	s:=Service{}
	answer,err:=s.Answer(t.Context(),Request{Question:"Luật quy hoạch áp dụng tại Hà Nội trước sáp nhập?"})
	if err!=nil || answer.Status!="needs_clarification" || !strings.Contains(answer.Message,"ngày nào"){
		t.Fatalf("old legal request must not pick today: %+v %v",answer,err)
	}
}
