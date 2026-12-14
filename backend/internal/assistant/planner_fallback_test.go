package assistant

import (
	"errors"
	"testing"

	"app/internal/assistant/planner"
	"app/internal/assistant/tools"
)

func TestPlannerUnavailableFallsBackOnlyForConfidentSourceReading(t *testing.T){
	client:=&fixtureLegalPlanner{err:errors.New("planner unavailable")}
	evidence:=&legalTurnTestEvidence{}
	s:=&Service{legalPlanner:client,tools:Toolset{
		ResolveLegalDocument:&tools.ResolveLegalDocumentTool{Reader:legalTurnTestDocuments{}},SearchLegalEvidence:evidence,
	}}
	const explicit="Điều nào quy định trách nhiệm của doanh nghiệp trong Luật Môi trường?"
	result,state,err:=s.AnswerTurn(t.Context(),Request{Question:explicit},ConversationState{})
	if err!=nil || result.Status!="answered" || len(evidence.calls)!=1 || state.Legal==nil ||
		state.Legal.DocumentTitle!="Luật Bảo vệ môi trường" || state.Legal.DocumentNumber!="72/2020/QH14"{
		t.Fatalf("clear request failed to read canonical document: %+v %+v %v",result,state,err)
	}
	got:=evidence.calls[0]
	if got.Question!=explicit || got.ReadMode!=legalModeTopic || got.ArticleNumber!="" || got.ClauseNumber!=""{
		t.Fatalf("fallback changed question or widened beyond source topic: %+v",got)
	}
	followUp, _, err := s.AnswerTurn(t.Context(), Request{Question:"Điều nào quy định trách nhiệm của doanh nghiệp?"},state)
	if err != nil || followUp.Status != "answered" || len(evidence.calls)!=2 || evidence.calls[1].ArticleNumber!="" {
		t.Fatalf("selected-document topic did not resume or carried a stale article: %+v %v",followUp,err)
	}
	for _,question:=range []string{
		"Luật Môi trường có áp dụng cho doanh nghiệp của tôi hiện nay không?",
		"Điều nào quy định trách nhiệm của doanh nghiệp?",
		"So sánh Luật Môi trường và Luật Đất đai.",
		"Điều nào quy định trách nhiệm của doanh nghiệp trong Luật Môi trường và dân số Hà Nội?",
	}{
		result,_,err=s.AnswerTurn(t.Context(),Request{Question:question},ConversationState{})
		if err!=nil || result.Status!="needs_clarification" || len(evidence.calls)!=2{
			t.Fatalf("%q: potentially ambiguous/applicability fallback: %+v %v",question,result,err)
		}
	}
}

func TestAcceptedPlannerClarificationAndUnsupportedAreDifferent(t *testing.T){
	client:=&fixtureLegalPlanner{out:planner.Output{
		SchemaVersion:planner.SchemaVersion,Status:planner.StatusNeedsClarification,Intent:planner.IntentLegal,AnswerPolicy:planner.PolicyNone,
		Clarification:&planner.Clarification{Message:"Bạn muốn tra quy định của văn bản nào?",Options:[]string{"Luật Bảo vệ môi trường","Luật Đất đai"}},
	}}
	s:=&Service{legalPlanner:client}
	req:=Request{Question:"Điều nào quy định nghĩa vụ của doanh nghiệp?"}
	directive,result:=s.planLegalTurn(t.Context(),req,ConversationState{},true)
	if directive!=nil || result==nil || result.Status!="needs_clarification" || result.Message!=client.out.Clarification.Message ||
		len(result.PlanningOptions)!=2 || result.PlanningOptions[1]!="Luật Đất đai"{
		t.Fatalf("validated clarification was replaced: %+v %+v",directive,result)
	}
	client.out=planner.Output{SchemaVersion:planner.SchemaVersion,Status:planner.StatusUnsupported,
		Intent:planner.IntentUnsupported,AnswerPolicy:planner.PolicyNone}
	directive,result=s.planLegalTurn(t.Context(),req,ConversationState{},true)
	if directive!=nil || result==nil || result.Status!="unsupported" || len(result.PlanningOptions)!=0{
		t.Fatalf("unsupported treated as clarification: %+v %+v",directive,result)
	}
}

func TestPlannerQueryIsKeptOnlyForValidatedReadyPlan(t *testing.T){
	client:=&fixtureLegalPlanner{out:topicPlanForTest()}
	s:=&Service{legalPlanner:client}
	req:=Request{Question:"Điều nào quy định trách nhiệm của doanh nghiệp?"}
	state:=currentDocumentForPlannerTest()
	client.out.ToolCalls[0].Arguments.Query="  trách nhiệm của doanh nghiệp  "
	directive,result:=s.planLegalTurn(t.Context(),req,state,true)
	if directive==nil || result!=nil || directive.SearchQuery!="trách nhiệm của doanh nghiệp"{
		t.Fatalf("validated explicit search query lost: %+v %+v",directive,result)
	}
	client.out.ToolCalls[0].Arguments.Query=""
	directive,result=s.planLegalTurn(t.Context(),req,state,true)
	if directive==nil || result!=nil || directive.SearchQuery!=client.out.Entities.LegalTopic{
		t.Fatalf("topic should fill an empty search query: %+v %+v",directive,result)
	}
}

func TestEnvironmentalLawAliasDoesNotCollapseOtherVersions(t *testing.T){
	q:="Điều nào quy định trách nhiệm của doanh nghiệp trong Luật Môi trường?"
	if title,_:=documentEntity(q,foldQuestion(q));title!="Luật Bảo vệ môi trường"{
		t.Fatalf("exact colloquial name was not normalized: %q",title)
	}
	for _,q:=range []string{
		"Tóm tắt Luật Môi trường sửa đổi",
		"Tóm tắt Luật Môi trường 2014",
		"Tóm tắt dự thảo Luật Môi trường",
		"Tóm tắt VBHN Luật Môi trường",
	}{
		if title,_:=documentEntity(q,foldQuestion(q));title=="Luật Bảo vệ môi trường"{
			t.Fatalf("qualified request %q silently collapsed to canonical law",q)
		}
	}
}

func TestPlannerUnavailableAsksForProjectDetailsOnEnvironmentalAssessment(t *testing.T) {
 s := &Service{legalPlanner:&fixtureLegalPlanner{err:errors.New("provider unavailable")}}
 result, _, err := s.AnswerTurn(t.Context(), Request{Question:"Doanh nghiệp tôi có phải lập ĐTM không?"},ConversationState{})
 if err != nil || result.Status != "needs_clarification" || result.Intent != IntentLegalLookup ||
 len(result.PlanningOptions)!=0 || !hasPhrase(foldQuestion(result.Message),"quy mo") {
  t.Fatalf("did not ask for specific project facts: %+v, %v", result,err)
 }
}
