package search

import "testing"

func TestStructuredLegalComparisonKeepsBothDocumentsAndQuestion(t *testing.T) {
	const question = "So sánh văn bản này với 31/2024/QH15"
	docs := []ComparisonDocument{{ID: "environment", Number: "72/2020/QH14"}, {ID: "land", Number:"31/2024/QH15"}}
	plan := RouteQuestion(Options{Question: question, Operation: "legal_comparison", ComparisonDocuments: docs})
	if plan.Route != RouteComparison || plan.NeedsClarification || plan.Question != question ||
		len(plan.ComparisonDocuments) != 2 || plan.ComparisonDocuments[0] != docs[0] || plan.ComparisonDocuments[1] != docs[1] {
		t.Fatalf("miscompiled paired comparison: %+v", plan)
	}
	docs[1].ID = docs[0].ID
	if reused := RouteQuestion(Options{Question: question, Operation: "legal_comparison", ComparisonDocuments: docs}); !reused.NeedsClarification {
		t.Fatal("must reject two references to the same document")
	}
}

func TestComparisonEvidenceRequiresTheActualDocumentAndStrictEligibility(t *testing.T) {
	records := []Evidence{
		{ID: "valid", DocumentID: "expected", DateRank: 0, AreaRank: 2},
		{ID: "wrong-document", DocumentID: "different", DateRank: 0, AreaRank: 2},
		{ID: "unknown-date", DocumentID: "expected", DateRank: 1, AreaRank: 2},
		{ID: "unknown-scope", DocumentID: "expected", DateRank: 0, AreaRank: 3},
		{ID: "source-reading", DocumentID: "expected", DateRank: -1, AreaRank: -1},
	}
	accepted := eligibleComparisonEvidence(records, "expected")
	if len(accepted) != 1 || accepted[0].ID != "valid" {
		t.Fatalf("accepted ineligible or wrong-document evidence: %+v", accepted)
	}
}
