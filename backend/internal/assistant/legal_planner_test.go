package assistant

import (
	"context"
	"errors"
	"testing"

	"app/internal/assistant/planner"
	"app/internal/assistant/tools"
)

type fixtureLegalPlanner struct {
	calls []planner.Input
	out planner.Output
	err error
}

func (f *fixtureLegalPlanner) Plan(_ context.Context, input planner.Input) (planner.Output,error) {
	f.calls=append(f.calls,input)
	return f.out,f.err
}

func topicPlanForTest() planner.Output {
	return planner.Output{
		SchemaVersion:1,Status:"ready",Intent:"legal_lookup",Operation:"search_within_document",AnswerPolicy:"compose",
		ContextRefs:planner.ContextRefs{Document:"current_document"},
		Entities:planner.Entities{LegalTopic:"trách nhiệm của doanh nghiệp"},
		ToolCalls:[]planner.ToolCall{{ID:"legal_search",Tool:"search_legal_evidence",
			Arguments:planner.ToolArguments{DocumentRef:"current_document",Query:"trách nhiệm của doanh nghiệp"},DependsOn:[]string{}}},
	}
}

func currentDocumentForPlannerTest() ConversationState {
	return ConversationState{LastIntent:IntentLegalLookup,Legal:&LegalContext{
		DocumentID:"environment-law",DocumentNumber:"72/2020/QH14",DocumentTitle:"Luật Bảo vệ môi trường",ArticleNumber:"1",AsOf:"2026-12-13",
	}}
}

func TestPlannerCompilesTopicWithoutReusingThePreviousArticle(t *testing.T) {
	f:=&fixtureLegalPlanner{out:topicPlanForTest()}
	source:=&legalTurnTestEvidence{}
	s:=&Service{legalPlanner:f,tools:Toolset{
		ResolveLegalDocument:&tools.ResolveLegalDocumentTool{Reader:legalTurnTestDocuments{}},SearchLegalEvidence:source,
	}}
	const question="Điều nào quy định trách nhiệm của doanh nghiệp?"
	out,_,err:=s.AnswerTurn(t.Context(),Request{Question:question},currentDocumentForPlannerTest())
	if err!=nil || out.Status!="answered" || len(f.calls)!=1 || len(source.calls)!=1{
		t.Fatalf("planned legal search did not run once: %+v err=%v plans=%d evidence=%d",out,err,len(f.calls),len(source.calls))
	}
	call:=source.calls[0]
	if call.Question!=question || call.DocumentID!="environment-law" || call.ArticleNumber!="" || call.ReadMode!="topic"{
		t.Fatalf("should only execute original question in verified current document: %+v",call)
	}
}

func TestPlannerFailureNeverRunsAmbiguousRegexTools(t *testing.T) {
	f:=&fixtureLegalPlanner{err:errors.New("provider failure")}
	s:=&Service{legalPlanner:f}
	out,state,err:=s.AnswerTurn(t.Context(),Request{Question:"Luật này có áp dụng cho doanh nghiệp của tôi không?"},currentDocumentForPlannerTest())
	if err!=nil || out.Status!="needs_clarification" || len(out.PlanningOptions)!=3 || len(f.calls)!=1 || state.Legal==nil{
		t.Fatalf("expected a safe clarification preserving context: %+v %v",out,err)
	}
}

func TestLegalPlannerBypassesExactAndPendingRequests(t *testing.T){
	f:=&fixtureLegalPlanner{}
	s:=&Service{legalPlanner:f}
	prior:=currentDocumentForPlannerTest()
	if d,out:=s.planLegalTurn(t.Context(),Request{Question:"Điều 5 Luật 72/2020/QH14"},prior,true);d!=nil || out!=nil{
		t.Fatalf("exact query should keep fast path: %+v %+v",d,out)
	}
	prior.Pending=&PendingClarification{Kind:"document"}
	s.planLegalTurn(t.Context(),Request{Question:"1"},prior,true)
	if len(f.calls)!=0{t.Fatal("planner was called for a server-owned guard")}
}

func TestLegalPlannerCompilerRejectsInventedDateAndReadDowngrade(t *testing.T) {
	p:=topicPlanForTest()
	state:=currentDocumentForPlannerTest()
	if _,ok:=compileLegalPlannerOutput(Request{Question:"Luật này còn áp dụng cho doanh nghiệp của tôi không?"},state,p);ok{
		t.Fatal("legal applicability cannot be downgraded to a read-only topic")
	}
	p.TemporalScope.LegalAsOf="2026-12-13"
	if _,ok:=compileLegalPlannerOutput(Request{Question:"Điều nào quy định trách nhiệm của doanh nghiệp?"},state,p);ok{
		t.Fatal("planner cannot supply a date not stated by user or prior explicit context")
	}
}
