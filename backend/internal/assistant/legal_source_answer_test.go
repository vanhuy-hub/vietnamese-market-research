package assistant

import (
	"context"
	"strings"
	"testing"

	"app/internal/assistant/tools"
	"app/internal/rag/search"
)

func TestSourceReadShowsUnverifiedTextButCannotBeApplicabilityEvidence(t *testing.T) {
	row := tools.LegalEvidenceOutput{
		DocumentID: "doc-1", DocumentNumber: "example", DocumentTitle: "Văn bản thử",
		Article: "1", Content: "Nội dung Điều 1.", ValidityStatus: "unknown",
		DateRank: -1, AreaRank: -1,
	}
	out := tools.SearchLegalEvidenceOutput{
		Status: "ok", Route: string(search.RouteDocumentSourceRead), AnswerMode: string(search.AnswerExtract),
		AsOf: "2026-12-13", Evidence: []tools.LegalEvidenceOutput{row},
	}
	got, err := (&Service{}).answerLegal(t.Context(), "Điều 1", out)
	if err != nil || got.Status != "answered" || len(got.Claims) != 1 ||
		len(got.Evidence) != 1 || got.AsOf != "" || !strings.Contains(got.Message, "chưa xác minh") {
		t.Fatalf("expected a cited reading without an applicability date, got %+v, error %v", got, err)
	}
	out.Route = string(search.RouteScopedSearch)
	if len(legalEvidence(out)) != 0 {
		t.Fatal("read-only citation leaked into strict applicability")
	}
}

func TestSourceReadCannotUseApplicabilityEvidence(t *testing.T) {
	rows := []tools.LegalEvidenceOutput{{
		DocumentID: "doc-1", Content: "Nội dung", DateRank: 0, AreaRank: 2,
	}}
	result, err := sourceReadAnswer("Điều 1", tools.SearchLegalEvidenceOutput{
		Status: "ok", Route: string(search.RouteDocumentSourceRead),
		AnswerMode: string(search.AnswerExtract), Evidence: rows,
	})
	if err != nil || result.Status != "insufficient_evidence" {
		t.Fatalf("expected separate evidence sets, got %+v, %v", result, err)
	}
}


type sourceTimeoutComposer struct{}

func (sourceTimeoutComposer) Compose(context.Context, string, string, search.Result) (search.Answer, error) {
	return search.Answer{}, context.DeadlineExceeded
}

func TestLegalComposerTimeoutReturnsGroundedSourcesWithoutConclusion(t *testing.T) {
	s := &Service{composer: sourceTimeoutComposer{}}
	out := tools.SearchLegalEvidenceOutput{
		Status: "ok", Route: string(search.RouteScopedSearch), AnswerMode: string(search.AnswerGenerate),
		Evidence: []tools.LegalEvidenceOutput{{
			DocumentID: "doc", DocumentNumber: "example", Content: "Nội dung gốc.",
			DateRank: 0, AreaRank: 2,
		}},
	}
	got, err := s.answerLegal(t.Context(), "Văn bản nào đang áp dụng?", out)
	if err != nil || got.Status != "lookup_only" || len(got.Claims) != 0 || len(got.Evidence) != 1 {
		t.Fatalf("expected grounded timeout fallback, got %+v, error %v", got, err)
	}
}
