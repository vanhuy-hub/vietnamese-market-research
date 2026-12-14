package assistant

import (
 "context"
 "testing"

 "app/internal/assistant/advisory"
 "app/internal/assistant/tools"
 "app/internal/domains"
)

func TestInvestmentIntentDoesNotStealSpecificQueries(t *testing.T) {
 for _,q:=range []string{"Muốn đầu tư ngành điện tử ở Hà Nội có ổn ko?","So sánh đầu tư logistics giữa Bắc Ninh và Hải Phòng","Đặt kho lạnh ở Hải Phòng có ổn không?"}{
  if !isInvestmentAdvisory(Request{Question:q},ConversationState{}) {t.Errorf("not routed: %q",q)}
 }
 for _,q:=range []string{"Mã tỉnh Bắc Ninh sau sáp nhập","Dân số Hà Nội năm 2025","Điều 5 Luật Đầu tư","Tôi có nên đầu tư cổ phiếu không?"}{
  if isInvestmentAdvisory(Request{Question:q},ConversationState{}) {t.Errorf("misrouted: %q",q)}
 }
 past:=ConversationState{LastIntent:IntentInvestmentAdvisory,Investment:&advisory.Context{Sector:"logistics",BoundaryCode:boundaryAfter2025}}
 if !isInvestmentAdvisory(Request{Question:"Còn Hải Phòng?"},past) || isInvestmentAdvisory(Request{Question:"Còn dân số Hà Nội?"},past) {t.Fatal("follow-up changed unrelated query or ignored investment scope")}
}

func TestInvestmentCohortUsesAllComparablePeers(t *testing.T) {
 empty:=int32(0)
 exp:=int32(2)
 source:=tools.IndicatorSourceReference{Name:"Bộ dữ liệu thử"}
 partial:=tools.IndicatorSourceReference{Name:"Bộ dữ liệu thử",SourceAreaCount:&empty,ExpectedSourceAreaCount:&exp}
 out:=tools.ListAreaRankingsOutput{
  Indicator:tools.IndicatorDefinitionOutput{Code:"freight_volume"},
  Boundary:tools.MarketBoundaryOutput{Code:boundaryAfter2025},Year:2025,Total:4,
  Items:[]tools.AreaRankingItemOutput{
   {AreaID:1,Value:15,Unit:"tấn",Source:source},
   {AreaID:2,Value:20,Unit:"tấn",Source:source},
   {AreaID:3,Value:20,Unit:"tấn",Source:source},
   {AreaID:4,Value:99,Unit:"tấn",Source:partial},
  },
 }
 want,values,ok:=investmentCohort(out,1,2025,"freight_volume")
 if want==nil || !ok || len(values)!=3 || values[2]!=20 {t.Fatalf("partial data entered cohort: %+v %v %v",want,values,ok)}
 out.Total=50
 if _,_,ok:=investmentCohort(out,1,2025,"freight_volume");ok {t.Fatal("unexpected score from incomplete cohort")}
 out.Total=4
 out.Items[2].Unit="nghìn tấn"
 if _,_,ok:=investmentCohort(out,1,2025,"freight_volume");ok {t.Fatal("mixed units must not yield a percentile")}
}

func TestInvestmentMissingEvidenceNeverConcludesFeasible(t *testing.T){
 s:=Service{tools:Toolset{ListProvinces:func(context.Context,string)([]domains.ProvinceSummary,error){
  return []domains.ProvinceSummary{{ID:22,Code:"24",Name:"Bắc Ninh",AdminLevel:1},{ID:23,Code:"31",Name:"Hải Phòng",AdminLevel:1}},nil
 }}}
 reply,_,err:=s.AnswerTurn(t.Context(),Request{Question:"So sánh đầu tư logistics giữa Bắc Ninh và Hải Phòng"},ConversationState{})
 if err!=nil || reply.Status!="insufficient_evidence" || reply.Investment==nil || len(reply.Investment.Candidates)!=2{t.Fatalf("missing evidence output: %+v %v",reply,err)}
 for _,a:=range reply.Investment.Candidates {
  if a.Assessment==nil || a.Assessment.Score!=nil || a.Assessment.ProvisionalScore!=nil || len(a.Assessment.Constraints)!=3{t.Fatalf("should not treat missing data as feasible: %+v",a)}
  for _,g:=range a.Assessment.Constraints {if g.Status!="unknown"{t.Fatalf("hard gate unexpectedly satisfied: %+v",g)}}
 }
}

