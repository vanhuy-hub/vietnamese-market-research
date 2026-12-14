package search

import "testing"

func TestResolvedDocumentContinuesOriginalArticle(t *testing.T) {
	p:=RouteQuestion(Options{Question:"Điều 5 nói gì?",DocumentID:"test-doc",DocumentNumber:"112/2025/QH15",ArticleNumber:"5"})
	if p.NeedsClarification || p.Route!=RouteExactProvision || p.ArticleNumber!="5" ||
		p.DocumentNumber!="112/2025/QH15" || p.DocumentID!="test-doc" {
		t.Fatalf("unexpected plan: %+v",p)
	}
}
