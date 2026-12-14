package legal

import (
	"strings"
	"testing"
)

func TestParseArticleOffsetsWithEthAndTrimmedBody(t *testing.T) {
	text := "Mở đầu\n\nÐiều 88. Tựa\n\n1.    Nội dung\n\n a) Điểm\n\nĐiều 89. Tựa\nKết thúc."
	doc, err := ParseDocument(Document{Text: text})
	if err != nil || len(doc.Articles) != 2 {
		t.Fatalf("articles=%+v err=%v", doc.Articles, err)
	}
	a := doc.Articles[0]
	if a.Number != "88" || a.SourceStart != strings.Index(text, "Ðiều 88") ||
		len(a.Clauses) != 1 || a.Clauses[0].SourceStart != strings.Index(text, "1. ") ||
		len(a.Clauses[0].Points) != 1 ||
		strings.TrimSpace(text[a.Clauses[0].Points[0].SourceStart:a.Clauses[0].Points[0].SourceEnd]) != "a) Điểm" {
		t.Fatalf("unexpected offsets: %+v", a)
	}
}
