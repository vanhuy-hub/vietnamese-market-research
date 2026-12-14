package chunker

import (
	"strings"
	"testing"

	"app/internal/rag/legal"
)

type wordCounter struct{}

func (wordCounter) Count(text string) (int, error) {
	return len(strings.Fields(text)), nil
}

func TestLongArticleIntroductionDoesNotBlockClauseWithoutPoints(t *testing.T) {
	intro := strings.Repeat("intro ", 150) + "intro_end"
	clause := "8. " + strings.Repeat("clause ", 50) + "clause_end"
	doc := legal.Document{
		ID: "doc",
		Articles: []legal.Article{{
			Number: "68", RawText: intro + "\n" + clause, Intro: intro,
			Clauses: []legal.Clause{{Number: "8", RawText: clause}},
		}},
	}
	chunker, err := NewLegalChunker(wordCounter{}, 32)
	if err != nil {
		t.Fatal(err)
	}
	chunks, err := chunker.ChunkDocument(doc)
	if err != nil {
		t.Fatal(err)
	}
	var foundIntro, foundClause bool
	for _, chunk := range chunks {
		if chunk.TokenCount > 32 || chunk.ArticleNumber != "68" {
			t.Fatalf("invalid chunk: %+v", chunk)
		}
		foundIntro = foundIntro || strings.Contains(chunk.Content, "intro_end")
		foundClause = foundClause || (chunk.ClauseNumber == "8" && strings.Contains(chunk.Content, "clause_end"))
	}
	if !foundIntro || !foundClause {
		t.Fatalf("content missing: intro=%t clause=%t", foundIntro, foundClause)
	}
}
