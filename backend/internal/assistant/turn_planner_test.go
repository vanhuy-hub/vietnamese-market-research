package assistant

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"app/internal/assistant/planner"
	"app/internal/assistant/tools"
	"app/internal/domains"
)

type turnPlannerFixture func(context.Context,planner.TurnInput)(planner.TurnPlan,error)
func (f turnPlannerFixture) PlanTurn(ctx context.Context,in planner.TurnInput)(planner.TurnPlan,error){return f(ctx,in)}

func plannerFirstFixtures()Toolset{
	return Toolset{ListProvinces:func(_ context.Context,boundary string)([]domains.ProvinceSummary,error){
		return []domains.ProvinceSummary{
			{ID:1,Name:"Bắc Ninh",AdminLevel:1},{ID:2,Name:"Hải Phòng",AdminLevel:1},
			{ID:3,Name:"Hà Nội",AdminLevel:1},{ID:4,Name:"Đồng Nai",AdminLevel:1},{ID:5,Name:"Quảng Ninh",AdminLevel:1},
		},nil
	}}
}

func TestPlannerFirstInvestmentWithoutRegexGate(t *testing.T){
	for _,tc:=range []struct{q,sector string; want []string}{
		{"Nên đầu tư kho logistics tại Bắc Ninh hay Hải Phòng?","logistics",[]string{"Bắc Ninh","Hải Phòng"}},
		{"So sánh Hà Nội và Bắc Ninh để mở trung tâm phân phối.","logistics",[]string{"Hà Nội","Bắc Ninh"}},
		{"Đồng Nai hay Hải Phòng phù hợp hơn để xây nhà máy điện tử?","electronics",[]string{"Đồng Nai","Hải Phòng"}},
		{"nen dat kho logictic o bac ninh hay hai phong","logistics",[]string{"Bắc Ninh","Hải Phòng"}},
		{"Hải phòng vs Bắc ninh, chỗ nào tiện ship hàng hơn?","logistics",[]string{"Hải Phòng","Bắc Ninh"}},
	}{
		t.Run(tc.q,func(t *testing.T){
			calls:=0
			s:=&Service{tools:plannerFirstFixtures(),turnPlanner:turnPlannerFixture(func(_ context.Context,in planner.TurnInput)(planner.TurnPlan,error){
				calls++
				if in.Question!=tc.q{t.Fatalf("original question changed: %q",in.Question)}
				// Quảng Ninh exists in the catalog but cannot be injected by the model.
				return planner.TurnPlan{Operation:"compare_investment_locations",Sector:tc.sector,Locations:[]string{"Quảng Ninh"}},nil
			})}
			res,next,err:=s.AnswerTurn(context.Background(),Request{Question:tc.q},ConversationState{})
			if err!=nil || calls!=1 || res.Intent!=IntentInvestmentAdvisory || res.Investment==nil || next.Investment==nil ||
				!reflect.DeepEqual(next.Investment.AreaNames,tc.want) || next.Investment.Sector!=tc.sector{
				t.Fatalf("calls=%d response=%+v next=%+v err=%v",calls,res,next.Investment,err)
			}
			if res.Status!="insufficient_evidence"{t.Fatalf("no factual DB in fixture; status=%s",res.Status)}
		})
	}
}

func TestPlannerFirstInvestmentRevisionKeepsState(t *testing.T){
	s:=&Service{tools:plannerFirstFixtures()}
	cases:=[]struct{q string;p planner.TurnPlan; names []string}{
		{"So sánh Bắc Ninh và Hải Phòng để đặt kho logistics 10 ha, ưu tiên cảng và cao tốc.",
			planner.TurnPlan{Operation:"compare_investment_locations",Sector:"logistics",Criteria:[]planner.Criterion{{Key:"port_access",Priority:"required"}}},[]string{"Bắc Ninh","Hải Phòng"}},
		{"Nếu ưu tiên giá đất hơn thì sao?",planner.TurnPlan{Operation:"revise_investment_analysis",Criteria:[]planner.Criterion{{Key:"land_cost",Priority:"preferred"}}},[]string{"Bắc Ninh","Hải Phòng"}},
		{"Loại Bắc Ninh khỏi danh sách.",planner.TurnPlan{Operation:"revise_investment_analysis",Remove:[]string{"Bắc Ninh"}},[]string{"Hải Phòng"}},
		{"Thêm Quảng Ninh vào so sánh.",planner.TurnPlan{Operation:"revise_investment_analysis",Add:[]string{"Quảng Ninh"}},[]string{"Hải Phòng","Quảng Ninh"}},
		{"Vốn của tôi khoảng 200 tỷ đồng.",planner.TurnPlan{Operation:"revise_investment_analysis"},[]string{"Hải Phòng","Quảng Ninh"}},
		{"Dự án cần khoảng 1.500 lao động.",planner.TurnPlan{Operation:"revise_investment_analysis"},[]string{"Hải Phòng","Quảng Ninh"}},
		{"Đổi loại dự án thành nhà máy linh kiện điện tử và tính lại.",planner.TurnPlan{Operation:"revise_investment_analysis",Sector:"electronics"},[]string{"Hải Phòng","Quảng Ninh"}},
	}
	var state ConversationState
	for i,tc:=range cases{
		s.SetTurnPlanner(turnPlannerFixture(func(_ context.Context,in planner.TurnInput)(planner.TurnPlan,error){
			if i>0 && !reflect.DeepEqual(in.Locations,cases[i-1].names){t.Fatalf("model input lost candidates: %+v",in)}
			return tc.p,nil
		}))
		out,next,err:=s.AnswerTurn(context.Background(),Request{Question:tc.q},state)
		if err!=nil || out.Investment==nil || next.Investment==nil || !reflect.DeepEqual(next.Investment.AreaNames,tc.names){
			t.Fatalf("case %d: response %+v, new state %+v, err %v",i,out,next.Investment,err)
		}
		state=next
	}
	p:=state.Investment
	if p.Sector!="electronics" || p.ProjectArea!="10 ha" || p.Budget!="200 tỷ đồng" || p.Workers!="1.500 lao động" || len(p.Criteria)!=2{
		t.Fatalf("lost project details %+v",p)
	}
}

func TestPlannerFirstIncentivesNeverSubstitutesPopulation(t *testing.T){
	s:=&Service{tools:plannerFirstFixtures(),turnPlanner:turnPlannerFixture(func(context.Context,planner.TurnInput)(planner.TurnPlan,error){
		return planner.TurnPlan{Operation:"compare_incentives"},nil
	})}
	out,next,err:=s.AnswerTurn(context.Background(),Request{Question:"So sánh ưu đãi đầu tư giữa Bắc Ninh và Hải Phòng."},ConversationState{})
	if err!=nil || out.Status!="insufficient_evidence" || len(out.Claims)!=2 || next.Investment==nil ||
		next.Investment.Mode!="compare_incentives" || strings.Contains(out.Message,"dân số"){
		t.Fatalf("response=%+v next=%+v err=%v",out,next,err)
	}
}

type plannerScopeEvidence func(context.Context,tools.SearchLegalEvidenceInput)(tools.SearchLegalEvidenceOutput,error)

func (f plannerScopeEvidence) Execute(ctx context.Context,in tools.SearchLegalEvidenceInput)(tools.SearchLegalEvidenceOutput,error){return f(ctx,in)}

func TestPlannerFirstIncentivesKeepsOnlyEligibleSources(t *testing.T){
	toolset:=plannerFirstFixtures()
	requests:=make(chan tools.SearchLegalEvidenceInput,2)
	toolset.SearchLegalEvidence=plannerScopeEvidence(func(_ context.Context,in tools.SearchLegalEvidenceInput)(tools.SearchLegalEvidenceOutput,error){
		requests<-in
		return tools.SearchLegalEvidenceOutput{Status:"ok",Evidence:[]tools.LegalEvidenceOutput{
			{DocumentID:"valid",Article:"5",Content:"Điều kiện hưởng ưu đãi theo loại dự án.",DateRank:0,AreaRank:0},
			{DocumentID:"unknown",Article:"3",Content:"Chưa rõ hiệu lực.",DateRank:1,AreaRank:0},
			{DocumentID:"wrong-scope",Article:"3",Content:"Không đúng phạm vi.",DateRank:0,AreaRank:3},
		}},nil
	})
	s:=&Service{tools:toolset,turnPlanner:turnPlannerFixture(func(context.Context,planner.TurnInput)(planner.TurnPlan,error){
		return planner.TurnPlan{Operation:"compare_incentives"},nil
	})}
	out,_,err:=s.AnswerTurn(context.Background(),Request{Question:"So sánh ưu đãi đầu tư giữa Bắc Ninh và Hải Phòng.",AsOf:"2025-09-10"},ConversationState{})
	if err!=nil || len(requests)!=2 || out.Status!="lookup_only" || len(out.Evidence)!=2{t.Fatalf("response %+v / %v",out,err)}
	seen:=map[int64]bool{}
	for len(requests)>0{
		in:=<-requests
		if in.AsOf!="2025-09-10" || in.Operation!="legal_applicability" || !in.KeywordOnly{t.Fatalf("incentive scope ignored: %+v",in)}
		seen[in.AreaID]=true
	}
	if !seen[1] || !seen[2]{t.Fatalf("wrong area scopes %v",seen)}
	for _,e:=range out.Evidence{if e.Legal.DocumentID!="valid" || e.Legal.CitationID!=e.ID{t.Fatalf("wrong evidence %+v",e)}}
}

func TestPlannerFirstUnavailableDoesNotReturnGenericMenu(t *testing.T){
	s:=&Service{turnPlanner:turnPlannerFixture(func(context.Context,planner.TurnInput)(planner.TurnPlan,error){
		return planner.TurnPlan{},planner.ErrProviderRateLimited
	})}
	out,_,err:=s.AnswerTurn(context.Background(),Request{Question:"Chỗ nào tiện ship hàng hơn?"},ConversationState{})
	if err!=nil || out.Status!="planner_unavailable" || out.Message==ambiguousIntentPrompt{
		t.Fatalf("response %+v, err %v",out,err)
	}
}
