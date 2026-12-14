package planner

import (
	"errors"
	"strings"
	"testing"
)

const validTopicPlan = `{"schema_version":1,"status":"ready","intent":"legal_lookup","operation":"search_within_document","answer_policy":"compose","context_refs":{"document":"current_document"},"entities":{"legal_topic":"trách nhiệm của doanh nghiệp"},"tool_calls":[{"id":"legal_search","tool":"search_legal_evidence","arguments":{"document_ref":"current_document","query":"trách nhiệm của doanh nghiệp"},"depends_on":[]}]}`

func fixtureTopicPlan()Output{
	return Output{SchemaVersion:SchemaVersion,Status:StatusReady,Intent:IntentLegal,Operation:OperationSearchWithinDocument,
		AnswerPolicy:PolicyCompose,ContextRefs:ContextRefs{Document:RefCurrentDocument},
		Entities:Entities{LegalTopic:"trách nhiệm của doanh nghiệp"},
		ToolCalls:[]ToolCall{{ID:"legal_search",Tool:ToolSearchLegalEvidence,
			Arguments:ToolArguments{DocumentRef:RefCurrentDocument,Query:"trách nhiệm của doanh nghiệp"}}},
	}
}

func fixtureTopicInput()Input{
	return Input{Question:"Điều nào nói về trách nhiệm của doanh nghiệp?",DocumentNumber:"72/2020/QH14",
		DocumentTitle:"Luật Bảo vệ môi trường",ArticleNumber:"1",ClauseNumber:"1"}
}

func TestPlannerStrictJSONShape(t *testing.T){
	decoded,err:=Decode([]byte(validTopicPlan))
	if err!=nil || decoded.Operation!=OperationSearchWithinDocument || decoded.ContextRefs.Document!=RefCurrentDocument{
		t.Fatalf("legal plan did not decode: %+v %v",decoded,err)
	}
	if err:=Validate(decoded,fixtureTopicInput());err!=nil{t.Fatal(err)}
	for _,test:=range []struct{name,raw string;want error}{
		{"unknown database ID",strings.Replace(validTopicPlan,"\"legal_topic\":","\"document_id\":\"secret-id\",\"legal_topic\":",1),errInvalidJSON},
		{"unknown raw SQL key",strings.Replace(validTopicPlan,"\"query\":","\"sql\":\"SELECT one\",\"query\":",1),errInvalidJSON},
		{"wrong case",strings.Replace(validTopicPlan,"\"schema_version\":","\"Schema_Version\":",1),errInvalidJSON},
		{"duplicate top level",strings.Replace(validTopicPlan,"\"status\":","\"status\":\"unsupported\",\"status\":",1),errDuplicateJSONKey},
		{"duplicate escaped nested",strings.Replace(validTopicPlan,"\"query\":","\"qu\\u0065ry\":\"other\",\"query\":",1),errDuplicateJSONKey},
		{"trailing objects",validTopicPlan+" {}",errInvalidJSON},
		{"trailing prose",validTopicPlan+" extra",errInvalidJSON},
		{"DAG dependency",strings.Replace(validTopicPlan,"\"depends_on\":[]","\"depends_on\":[\"previous\"]",1),errInvalidJSON},
		{"multiple tool proposals",strings.Replace(validTopicPlan,"\"tool_calls\":[","\"tool_calls\":[{\"id\":\"early\",\"tool\":\"search_legal_evidence\",\"arguments\":{},\"depends_on\":[]},",1),errInvalidJSON},
		{"unknown tool",strings.Replace(validTopicPlan,"search_legal_evidence","run_sql",1),errInvalidJSON},
		{"oversized transport JSON",validTopicPlan+strings.Repeat(" ",MaxJSONBytes),errInvalidJSON},
		{"null required tools",strings.Replace(validTopicPlan,"\"depends_on\":[]","\"depends_on\":null",1),errInvalidJSON},
	}{
		t.Run(test.name,func(t *testing.T){
			if _,err:=Decode([]byte(test.raw));!errors.Is(err,test.want){t.Fatalf("expected %v, got %v",test.want,err)}
		})
	}
}

func TestPlannerGroundsCurrentDocumentAndNeverDowngradesApplicability(t *testing.T){
	input:=fixtureTopicInput()
	if err:=Validate(fixtureTopicPlan(),input);err!=nil{t.Fatal(err)}
	for _,test:=range []struct{name string;mutate func(*Output,*Input);want error}{
		{"missing current doc",func(p *Output,i *Input){i.DocumentNumber="";i.DocumentTitle=""},errScope},
		{"different selected document",func(p *Output,_ *Input){p.Entities.DocumentNumber="31/2024/QH15"},errScope},
		{"different selected title",func(p *Output,_ *Input){p.Entities.DocumentTitle="Luật Đầu tư"},errScope},
		{"stale current article in topic",func(p *Output,_ *Input){p.Entities.ArticleNumber="1"},errEntity},
		{"invented date",func(p *Output,_ *Input){p.TemporalScope.LegalAsOf="2026-03-01"},errScope},
		{"weaken legal applicability",func(_ *Output,i *Input){i.RequireApplicability=true},errOperation},
		{"direct legal conclusion",func(p *Output,_ *Input){p.Operation=OperationLegalApplicability;p.AnswerPolicy=PolicyDirect},errOperation},
		{"unknown operation",func(p *Output,_ *Input){p.Operation="invest_recommendation"},errOperation},
		{"unknown tool override",func(p *Output,_ *Input){p.ToolCalls[0].Tool="run_sql"},errTools},
		{"SQL impersonating topic query",func(p *Output,_ *Input){p.ToolCalls[0].Arguments.Query="SELECT something FROM a_table"},errTools},
		{"missing tool",func(p *Output,_ *Input){p.ToolCalls=nil},errTools},
		{"mismatched tool document",func(p *Output,_ *Input){p.ToolCalls[0].Arguments.DocumentRef=""},errTools},
	}{
		t.Run(test.name,func(t *testing.T){
			p,i:=fixtureTopicPlan(),fixtureTopicInput()
			test.mutate(&p,&i)
			if err:=Validate(p,i);!errors.Is(err,test.want){t.Fatalf("expected %v, got %v",test.want,err)}
		})
	}
}

func TestPlannerGroundsExplicitDateProvisionAndDocument(t *testing.T){
	p:=fixtureTopicPlan()
	p.Operation=OperationReadExactProvision
	p.AnswerPolicy=PolicyDirect
	p.ContextRefs=ContextRefs{}
	p.Entities=Entities{DocumentNumber:"31 / 2024 / QH15",ArticleNumber:"2",ClauseNumber:"1"}
	p.TemporalScope.LegalAsOf="2024-12-31"
	p.ToolCalls[0].Arguments=ToolArguments{}
	input:=Input{Question:"Trích khoản 1 Điều 2 của Luật Đất đai 31/2024/QH15, mốc ngày 31/12/2024."}
	if err:=Validate(p,input);err!=nil{t.Fatal(err)}
	p.Entities.DocumentNumber="31/2023/QH15"
	if err:=Validate(p,input);!errors.Is(err,errEntity){t.Fatalf("wrong number: %v",err)}
	p.Entities.DocumentNumber="31/2024/QH15"
	p.Entities.ClauseNumber="2"
	if err:=Validate(p,input);!errors.Is(err,errEntity){t.Fatalf("wrong clause: %v",err)}
	p.Entities.ClauseNumber="1"
	p.TemporalScope.LegalAsOf="2024-02-30"
	if err:=Validate(p,input);!errors.Is(err,errScope){t.Fatalf("invalid date: %v",err)}
}

func TestPlannerClarificationCannotCarrySideEffects(t *testing.T){
	p:=Output{SchemaVersion:SchemaVersion,Status:StatusNeedsClarification,Intent:IntentLegal,AnswerPolicy:PolicyNone,
		Clarification:&Clarification{Message:"Bạn muốn tra văn bản nào?",Options:[]string{"Nhập tên","Nhập số hiệu"}}}
	input:=Input{Question:"Điều 2 nói gì?"}
	if err:=Validate(p,input);err!=nil{t.Fatal(err)}
	p.ToolCalls=fixtureTopicPlan().ToolCalls
	if err:=Validate(p,input);!errors.Is(err,errOperation){t.Fatalf("clarification proposed tool: %v",err)}
	p.ToolCalls=nil
	p.Clarification.Options=[]string{"Số hiệu","So hieu"}
	if err:=Validate(p,input);!errors.Is(err,errClarification){t.Fatalf("duplicate option: %v",err)}
	offtopic:=Output{SchemaVersion:SchemaVersion,Status:StatusUnsupported,Intent:IntentUnsupported,AnswerPolicy:PolicyNone}
	if err:=Validate(offtopic,Input{Question:"Có nên đầu tư ở đây?"});err!=nil{t.Fatal(err)}
}
