package assistant

import (
	"strings"
	"testing"

	"app/internal/assistant/tools"
)

func TestMarketQADoesNotSubstituteTotals(t *testing.T){
	s:=Service{}
	for _,q:=range []string{
		"Tỷ lệ dân số thành thị của Hà Nội năm 2025 là bao nhiêu?",
		"Dân số nữ của Hà Nội năm 2025 là bao nhiêu?",
		"Dân số nam của Hà Nội năm 2025 là bao nhiêu?",
		"Lượng mưa trung bình của Hà Nội tháng 8 năm 2025?",
		"GRDP Hà Nội năm 2024 phân theo khu vực kinh tế như thế nào?",
		"Dân số trung bình của tất cả các phường của Bắc Ninh năm 2025?",
	}{
		out,err:=s.Answer(t.Context(),Request{Question:q})
		if err!=nil || out.Status!="insufficient_evidence" || len(out.Claims)!=0 || len(out.Evidence)!=0{
			t.Fatalf("%s: %+v %v",q,out,err)
		}
	}
}

func TestMarketQAAliasesAndYears(t *testing.T){
	for _,tt:=range []struct{q,code string;want Intent;first,last int16}{
		{"Số dự án FDI của Hà Nội năm 2024?","annual_fdi_project_count",IntentAreaSnapshot,0,0},
		{"Hà Nội có bao nhiêu phụ nữ làm việc trong doanh nghiệp năm 2024?","female_enterprise_employees",IntentAreaSnapshot,0,0},
		{"Dân số Hà Nội năm 2025 tăng bao nhiêu so với năm 2024?","population",IntentIndicatorSeries,2024,2025},
		{"Dân số Hà Nội năm 2024 và năm 2025?","population",IntentIndicatorSeries,2024,2025},
		{"So sánh dân số Hà Nội năm 2024 và 2025","population",IntentIndicatorSeries,2024,2025},
		{"So sánh diện tích và dân số Hà Nội với tỉnh Bắc Ninh năm 2025.","population",IntentIndicatorComparison,0,0},
	}{
		route,prompt:=routeQuestion(Request{Question:tt.q})
		if prompt!="" || route.Intent!=tt.want || route.IndicatorCode!=tt.code || route.FromYear!=tt.first || route.ToYear!=tt.last{
			t.Fatalf("%s: %+v %s",tt.q,route,prompt)
		}
	}
	if codes:=explicitMarketIndicators(nil,"So sánh diện tích và dân số Hà Nội với tỉnh Bắc Ninh năm 2025.");len(codes)!=2 || codes[0]!="area" || codes[1]!="population"{
		t.Fatalf("multi-indicator parsing: %v",codes)
	}
}

func TestMarketQAExplicitYearsAndMultiIndicatorEvidence(t *testing.T){
	out:=tools.GetIndicatorSeriesOutput{Area:tools.MarketAreaReference{Name:"Hà Nội"},
		Indicator:tools.IndicatorDefinitionOutput{Code:"population",Name:"Dân số"},
		FromYear:2022,ToYear:2025,
		Series:[]tools.IndicatorSeriesGroupOutput{{Unit:"người",Points:[]tools.IndicatorSeriesPointOutput{
			{Year:2022,Value:100},{Year:2023,Value:120},{Year:2025,Value:125},
		}}},
	}
	result:=seriesAnswerForYears(out,[]int16{2022,2024,2025})
	if len(result.Evidence)!=2 || len(result.Claims)!=1 || strings.Contains(result.Claims[0].Text,"2023") ||
		!strings.Contains(result.Claims[0].Text,"2024") || !strings.Contains(result.Claims[0].Text,"+25 người"){
		t.Fatalf("year subset with explicit delta: %+v",result)
	}
	result=seriesAnswerForYears(out,[]int16{2022,2024})
	if len(result.Evidence)!=1 || strings.Contains(result.Claims[0].Text,"Thay đổi"){
		t.Fatalf("missing endpoint must not produce change: %+v",result)
	}
	sets:=[]tools.GetAreaIndicatorsOutput{
		{Area:tools.MarketAreaReference{Name:"Hà Nội"},Observations:[]tools.AreaIndicatorObservation{
			{IndicatorCode:"area",IndicatorName:"Diện tích",Year:2025,Unit:"km²",Value:10},
			{IndicatorCode:"population",IndicatorName:"Dân số",Year:2025,Unit:"người",Value:20},
		}},
		{Area:tools.MarketAreaReference{Name:"Bắc Ninh"},Observations:[]tools.AreaIndicatorObservation{
			{IndicatorCode:"area",IndicatorName:"Diện tích",Year:2025,Unit:"km²",Value:7},
			{IndicatorCode:"population",IndicatorName:"Dân số",Year:2025,Unit:"người",Value:8},
		}},
	}
	result=compareSeveralIndicators([]string{"area","population"},2025,sets)
	if len(result.Claims)!=2 || len(result.Evidence)!=4 || result.Claims[1].EvidenceIDs[0]!="E3"{
		t.Fatalf("independent evidence per indicator: %+v",result)
	}
	sets[1].Observations=sets[1].Observations[:1]
	result=compareSeveralIndicators([]string{"area","population"},2025,sets)
	if len(result.Claims)!=1 || len(result.Evidence)!=2 || !strings.Contains(result.Message,"Dân số"){
		t.Fatalf("honest partial comparison: %+v",result)
	}
}

func TestMarketQABoundaryOverride(t *testing.T){
	q:="Dân số Hà Nội năm 2025 còn nếu tính theo địa giới trước sáp nhập thì sao?"
	route,prompt:=routeQuestion(Request{Question:q,BoundaryCode:boundaryAfter2025})
	if prompt!="" || route.BoundaryCode!=boundaryBefore2025{
		t.Fatalf("explicit text must override payload: %+v %s",route,prompt)
	}
	_,prompt=routeQuestion(Request{Question:"So sánh dân số Hà Nội trước sáp nhập và sau sáp nhập năm 2025"})
	if prompt==""{t.Fatal("mixed boundary must not use arbitrary one")}
	s:=Service{}
	previous:=ConversationState{LastIntent:IntentAreaSnapshot,Market:&MarketContext{
		IndicatorCode:"population",Year:2025,Areas:[]AreaContext{{Name:"Hà Nội",AdminLevel:1,BoundaryCode:boundaryAfter2025}},
	}}
	next,err:=s.marketFollowUp(t.Context(),Request{Question:"Còn theo địa giới trước sáp nhập thì sao?",BoundaryCode:boundaryAfter2025},previous)
	if err!=nil || next.AreaName!="Hà Nội" || next.BoundaryCode!=boundaryBefore2025 || next.IndicatorCode!="population" || next.Year!=2025{
		t.Fatalf("boundary-only follow-up: %+v %v",next,err)
	}
}
