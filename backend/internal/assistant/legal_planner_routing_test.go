package assistant

import (
	"errors"
	"testing"

	"app/internal/assistant/planner"
	"app/internal/assistant/tools"
)

const misspelledNamedTopic = "trách nghiệm doanh nghiệp trong luật bảo vệ môi trường"

func TestRelaxedLegalPlannerCandidatesPreserveNonLegalRouting(t *testing.T) {
	for _, text := range []string{misspelledNamedTopic, "Chế tài khi xả thải", "trách nghiệm trong luật này"} {
		if !candidateForLegalPlanner(Request{Question:text},currentDocumentForPlannerTest()) {
			t.Errorf("legal cue bypassed Planner: %q",text)
		}
	}
	for _, text := range []string{"Dân số Hà Nội", "Liệt kê các khu công nghiệp theo bản đồ", "Điều kiện tự nhiên của tỉnh Bắc Ninh"} {
		if candidateForLegalPlanner(Request{Question:text},currentDocumentForPlannerTest()) {
			t.Errorf("market routing was intercepted: %q",text)
		}
	}
}

func TestPlannerShortNamedSourceWithStalePending(t *testing.T) {
	for _, kind := range []string{"area","indicator","document"} {
		t.Run(kind,func(t *testing.T){
			out:=topicPlanForTest()
			out.ContextRefs=planner.ContextRefs{}
			out.Entities.DocumentTitle="luật bảo vệ môi trường"
			out.ToolCalls[0].Arguments.DocumentRef=""
			f:=&fixtureLegalPlanner{out:out}
			e:=&legalTurnTestEvidence{}
			s:=&Service{legalPlanner:f,tools:Toolset{
				ResolveLegalDocument:&tools.ResolveLegalDocumentTool{Reader:legalTurnTestDocuments{}},SearchLegalEvidence:e,
			}}
			prior:=ConversationState{Pending:&PendingClarification{Kind:kind,OriginalQuestion:"Câu hỏi cũ"}}
			answer,next,err:=s.AnswerTurn(t.Context(),Request{Question:misspelledNamedTopic},prior)
			if err!=nil || answer.Status!="answered" || len(f.calls)!=1 || len(e.calls)!=1 || next.Pending!=nil {
				t.Fatalf("pending swallowed standalone a legal topic: %+v %v calls=%d/%d",answer,err,len(f.calls),len(e.calls))
			}
			input:=e.calls[0]
			if input.Question!=misspelledNamedTopic || input.SearchQuery!="trách nhiệm của doanh nghiệp" ||
				input.DocumentID!="environment-law" || input.ReadMode!=legalModeTopic {
				t.Fatalf("query must be normalized only for retrieval: %+v",input)
			}
		})
	}
}

func TestPlannerDoesNotInterceptAnActualDocumentChoice(t *testing.T) {
	f:=&fixtureLegalPlanner{}
	s:=&Service{legalPlanner:f}
	prior:=ConversationState{Pending:&PendingClarification{Kind:"document",Choices:[]tools.DocumentCandidate{
		{ID:"environment-law",Number:"72/2020/QH14",Title:"Luật Bảo vệ môi trường"},
	}}}
	for _, text := range []string{"1","Luật Bảo vệ môi trường","72/2020/QH14"} {
		d,r:=s.planLegalTurn(t.Context(),Request{Question:text},prior,true)
		if d!=nil || r!=nil || len(f.calls)!=0 { t.Fatalf("selection went to Planner: %q",text) }
	}
}

func TestSourceTopicFallbackForMisspelledFragmentKeepsApplicabilityStrict(t *testing.T) {
	f:=&fixtureLegalPlanner{err:errors.New("503")}
	s:=&Service{legalPlanner:f}
	d,r:=s.planLegalTurn(t.Context(),Request{Question:misspelledNamedTopic},ConversationState{},true)
	if r!=nil || d==nil || d.ReadMode!=legalModeTopic || d.SearchQuery!="trách nhiệm của doanh nghiệp" {
		t.Fatalf("did not compile safe source-only fallback: %+v %+v",d,r)
	}
	for _, question:=range []string{
		"Doanh nghiệp tôi có bắt buộc lập ĐTM không theo Luật Bảo vệ môi trường?",
		"Trách nhiệm doanh nghiệp trong Luật Bảo vệ môi trường hay Luật Đất đai",
		"Chạy SQL trong Luật Bảo vệ môi trường",
	} {
		if fallback:=deterministicNamedSourceTopic(Request{Question:question}); fallback!=nil {
			t.Errorf("unsafe source fallback: %q %+v",question,fallback)
		}
	}
}
