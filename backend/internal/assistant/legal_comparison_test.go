package assistant

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"app/internal/assistant/planner"
	"app/internal/assistant/tools"
	dbgen "app/internal/platform/database/sqlc"
	"app/internal/rag/search"
)

type comparisonDocumentFixture struct {
	lookups []string
}

func (f *comparisonDocumentFixture) SearchAssistantLegalDocuments(_ context.Context, req dbgen.SearchAssistantLegalDocumentsParams) ([]dbgen.SearchAssistantLegalDocumentsRow, error) {
	f.lookups = append(f.lookups, req.SearchText)
	switch req.SearchText {
	case "72/2020/QH14":
		return []dbgen.SearchAssistantLegalDocumentsRow{{ID: "environment-law", DocumentNumber: "72/2020/QH14", MatchRank: 0}}, nil
	case "31/2024/QH15":
		return []dbgen.SearchAssistantLegalDocumentsRow{{ID: "land-law", DocumentNumber: "31/2024/QH15", MatchRank: 0}}, nil
	default:
		return nil, nil
	}
}

type comparisonEvidenceFixture struct {
	calls []tools.SearchLegalEvidenceInput
}

func (f *comparisonEvidenceFixture) Execute(_ context.Context, in tools.SearchLegalEvidenceInput) (tools.SearchLegalEvidenceOutput, error) {
	f.calls = append(f.calls, in)
	return tools.SearchLegalEvidenceOutput{Status: "insufficient_evidence", Route: string(search.RouteComparison), AsOf: in.AsOf}, nil
}

func TestLegalContextComparisonVerifiesBothDocumentsWithoutRewritingQuestion(t *testing.T) {
	question := "So sánh văn bản này với 31/2024/QH15"
	state := currentDocumentForPlannerTest()
	for _, name := range []string{"validated_planner", "deterministic_without_planner", "planner_timeout"} {
		t.Run(name, func(t *testing.T) {
			docs := &comparisonDocumentFixture{}
			evidence := &comparisonEvidenceFixture{}
			s := &Service{tools: Toolset{
				ResolveLegalDocument: &tools.ResolveLegalDocumentTool{Reader: docs},
				SearchLegalEvidence: evidence,
			}}
			if name == "planner_timeout" {
				s.legalPlanner = &fixtureLegalPlanner{err:errors.New("timeout")}
			}
			if name == "validated_planner" {
				s.legalPlanner = &fixtureLegalPlanner{out: planner.Output{
					SchemaVersion: planner.SchemaVersion, Status: planner.StatusReady, Intent: planner.IntentLegal,
					Operation: planner.OperationLegalComparison, AnswerPolicy: planner.PolicyCompose,
					ContextRefs: planner.ContextRefs{Document: planner.RefCurrentDocument},
					Entities: planner.Entities{DocumentNumber: "31/2024/QH15"},
					ToolCalls: []planner.ToolCall{{ID: "compare", Tool: planner.ToolSearchLegalEvidence,
						Arguments: planner.ToolArguments{DocumentRef: planner.RefCurrentDocument}}},
				}}
			}
			out, next, err := s.AnswerTurn(t.Context(), Request{Question: question}, state)
			if err != nil || out.Status != "insufficient_evidence" || len(evidence.calls) != 1 {
				t.Fatalf("wanted one strict comparison attempt, not clarification/compose: out=%+v err=%v calls=%v", out, err, evidence.calls)
			}
			if !reflect.DeepEqual(docs.lookups, []string{"72/2020/QH14", "31/2024/QH15"}) {
				t.Fatalf("not both fresh catalog lookups: %v", docs.lookups)
			}
			call := evidence.calls[0]
			want := []search.ComparisonDocument{{ID:"environment-law", Number:"72/2020/QH14"}, {ID:"land-law", Number:"31/2024/QH15"}}
			if call.Question != question || call.Operation != planner.OperationLegalComparison || call.ReadMode != "" ||
				call.DocumentID != "" || !reflect.DeepEqual(call.ComparisonDocuments, want) {
				t.Fatalf("bad comparison input: %+v", call)
			}
			if next.Legal == nil || next.Legal.DocumentID != state.Legal.DocumentID {
				t.Fatalf("comparison replaced selected document: %+v", next.Legal)
			}
		})
	}
}

func TestLegalContextComparisonRejectsUnverifiedCurrentID(t *testing.T) {
	docs := &comparisonDocumentFixture{}
	evidence := &comparisonEvidenceFixture{}
	s := &Service{tools: Toolset{
		ResolveLegalDocument: &tools.ResolveLegalDocumentTool{Reader: docs},
		SearchLegalEvidence: evidence,
	}}
	state := currentDocumentForPlannerTest()
	state.Legal.DocumentID = "forged-document"
	out, _, err := s.AnswerTurn(t.Context(), Request{Question: "So sánh văn bản này với 31/2024/QH15"}, state)
	if err != nil || out.Status != "needs_clarification" || len(evidence.calls) != 0 {
		t.Fatalf("stale or forged ID cannot be used: out=%+v err=%v calls=%v", out, err, evidence.calls)
	}
}
