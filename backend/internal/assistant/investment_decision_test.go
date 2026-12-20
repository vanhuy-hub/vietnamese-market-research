package assistant

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"app/internal/assistant/advisory"
	"app/internal/assistant/advisory/composer"
	"app/internal/assistant/tools"
)

func decisionEvidence(id string,area AreaContext,year int16,value float64) Evidence {
	return Evidence{ID:id,Area:&tools.MarketAreaReference{ID:area.ID,Name:area.Name,BoundaryCode:area.BoundaryCode},
		Observation:&tools.AreaIndicatorObservation{IndicatorCode:"freight_volume",Year:year,Unit:"tấn",Value:value,Source:tools.IndicatorSourceReference{Name:"Fixture",Table:"freight"}}}
}
func decisionFixture() ([]AreaContext,[]Evidence) {
	a:=[]AreaContext{{ID:1,Name:"Hà Nội",BoundaryCode:boundaryAfter2025},{ID:2,Name:"Bắc Ninh",BoundaryCode:boundaryAfter2025}}
	return a,[]Evidence{decisionEvidence("E1",a[0],2024,300),decisionEvidence("E2",a[0],2025,264),decisionEvidence("E3",a[1],2025,90)}
}

func TestDecisionFallbackUsesSameYearAndCitedConditionalLead(t *testing.T){
	areas,ev:=decisionFixture()
	out:=Result{Status:"answered",Evidence:ev,Claims:[]Claim{{Text:"Bảng chỉ tiêu cũ"}}}
	s:=&Service{}
	s.composeInvestmentDecision(t.Context(),Request{Question:"So sánh Hà Nội và Bắc Ninh để mở trung tâm phân phối."},"compare_investment_locations","logistics",areas,&out)
	if len(out.Claims)!=4 || !strings.Contains(out.Claims[0].Text,"Nếu sàng lọc trước") ||
		!strings.Contains(out.Claims[0].Text,"khảo sát Hà Nội") ||
		!reflect.DeepEqual(out.Claims[0].EvidenceIDs,[]string{"E2","E3"}) ||
		!strings.Contains(out.Claims[1].Text,"2025") || out.Claims[3].Text!="Bảng chỉ tiêu cũ" {
		t.Fatalf("claims=%+v",out.Claims)
	}
}

func TestDecisionDoesNotChooseByFreightWhenCostExplicit(t *testing.T){
	a,ev:=decisionFixture()
	b:=makeDecisionBrief(Request{Question:"So sánh Hà Nội và Bắc Ninh, ưu tiên giá thuê kho"},"compare_investment_locations","logistics",a,ev)
	if strings.Contains(b.lead[0].text,"khảo sát Hà Nội")||len(b.lead[0].refs)!=0{t.Fatalf("lead=%+v",b.lead)}
	ev[2].Observation.Year=2026
	if _,ok:=matchedDecisionFreight(a,ev);ok{t.Fatal("cross-year evidence was compared")}
}

func TestDecisionAgricultureDoesNotSubstituteDemographics(t *testing.T){
	b:=makeDecisionBrief(Request{Question:"Muốn đầu tư nông nghiệp ở Cao Bằng có được không"},"assess_project","unknown",nil,nil)
	if b.goal!="agriculture" || !strings.Contains(b.next[0].text,"thổ nhưỡng") || len(b.lead[0].refs)>0{t.Fatalf("brief=%+v",b)}
}

type decisionFixtureClient struct{ invalid bool; calls *int }
func (f decisionFixtureClient) Compose(context.Context,composer.Input)(composer.Output,error){return composer.Output{},composer.ErrInvalid}
func (f decisionFixtureClient) ComposeDecision(_ context.Context,in composer.DecisionInput)(composer.Decision,error){
	*f.calls = *f.calls + 1
	lead:=in.Lead[0].ID
	if f.invalid{lead="fake_financial_conclusion"}
	return composer.Decision{Lead:lead,Tradeoff:in.Tradeoff[1].ID,Next:in.Next[1].ID},nil
}
func TestDecisionUsesValidatedModelStructureAndKeepsFallback(t *testing.T){
	a,ev:=decisionFixture()
	for _,invalid:=range []bool{false,true}{
		calls:=0
		s:=&Service{advisoryService:advisory.Service{Composer:decisionFixtureClient{invalid:invalid,calls:&calls}}}
		out:=Result{Status:"answered",Evidence:ev}
		s.composeInvestmentDecision(t.Context(),Request{Question:"So sánh Hà Nội và Bắc Ninh để mở trung tâm phân phối"},"compare_investment_locations","logistics",a,&out)
		if calls!=1 || len(out.Claims)!=3{t.Fatalf("calls=%d result=%+v",calls,out)}
		access:=strings.Contains(out.Claims[2].Text,"khung giờ")
		if access==invalid || !strings.Contains(out.Claims[0].Text,"khảo sát Hà Nội"){t.Fatalf("invalid=%v claims=%+v",invalid,out.Claims)}
	}
}
