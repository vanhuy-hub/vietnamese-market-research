package assistant

import (
	"context"
	"reflect"
	"testing"

	"app/internal/assistant/planner"
	"app/internal/assistant/tools"
)

func TestIndependentQAV2RecoversExplicitBusinessGoals(t *testing.T) {
	for _, providerError := range []error{nil, planner.ErrProviderRateLimited} {
		for _, tc := range []struct {
			question string
			intent   Intent
			areas    []string
		}{
			{"Nên đầu tư kho logistics tại Bắc Ninh hay Hải Phòng?", IntentInvestmentAdvisory, []string{"Bắc Ninh", "Hải Phòng"}},
			{"Chính sách đầu tư tại Bắc Ninh", IntentInvestmentAdvisory, []string{"Bắc Ninh"}},
			{"Đặc điểm logistics của Hải Phòng", Intent("area_profile"), nil},
		} {
			t.Run(tc.question, func(t *testing.T) {
				s := Service{tools: plannerFirstFixtures(), turnPlanner: turnPlannerFixture(func(context.Context, planner.TurnInput) (planner.TurnPlan, error) {
					return planner.TurnPlan{Operation: "indicator_lookup", Indicator: "population"}, providerError
				})}
				out, state, err := s.AnswerTurn(t.Context(), Request{Question: tc.question}, ConversationState{})
				if err != nil || out.Intent != tc.intent || out.Status == "planner_unavailable" || out.Status == "needs_clarification" {
					t.Fatalf("provider=%v result=%+v err=%v", providerError, out, err)
				}
				if tc.areas == nil && out.Investment != nil {
					t.Fatalf("plain logistics profile unexpectedly produced investment scoring: %+v", out.Investment)
				}
				if tc.areas != nil && (state.Investment == nil || !reflect.DeepEqual(state.Investment.AreaNames, tc.areas)) {
					t.Fatalf("provider=%v did not retain all grounded areas: %+v", providerError, state.Investment)
				}
			})
		}
	}
}

func TestIndependentQAV2LegalTypoChangesExplicitDocument(t *testing.T) {
	evidence := &legalTurnTestEvidence{}
	s := Service{tools: Toolset{
		ResolveLegalDocument: &tools.ResolveLegalDocumentTool{Reader: legalTurnTestDocuments{}},
		SearchLegalEvidence:  evidence,
	}}
	state := ConversationState{LastIntent: IntentLegalLookup, Legal: &LegalContext{
		DocumentID: "investment-law", DocumentNumber: "143/2025/QH15", DocumentTitle: "Luật Đầu tư",
	}}
	for _, q := range []string{
		"trách nghiệm của nhà đầu tư trong luật bảo vệ môi trường như nào",
		"những trách nghiệm của nhà đầu tư",
	} {
		before := len(evidence.calls)
		out, next, err := s.AnswerTurn(t.Context(), Request{Question: q}, state)
		if err != nil || len(evidence.calls) != before+1 || out.Status != "answered" {
			t.Fatalf("%q: out=%+v calls=%+v err=%v", q, out, evidence.calls, err)
		}
		call := evidence.calls[before]
		if call.DocumentNumber != "72/2020/QH14" || call.ReadMode != legalModeTopic || call.Question != q {
			t.Fatalf("%q: wrong retrieval: %+v", q, call)
		}
		state = next
	}
}
