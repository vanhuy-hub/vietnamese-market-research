package chunker

import (
	"reflect"
	"strings"
	"testing"

	"app/internal/rag/legal"
)

func TestChunkPagesPreservesPageAndNoInventedProvision(t *testing.T) {
	p1 := "Điều 1. Tên thật\n" + strings.Repeat("dòng dài ", 40) + "\ncuối trang"
	p2 := "1. Hải Châu 25\n2. Cẩm Lệ 34"
	doc := legal.Document{ID: "test", Number: "773/QĐ-UBND", Text: p1 + "\n" + p2, Pages: []legal.PageSpan{
		{Number: 1, StartOffset: 0, EndOffset: len(p1)},
		{Number: 3, StartOffset: len(p1) + 1, EndOffset: len(p1) + 1 + len(p2)},
	}}
	c, err := NewLegalChunker(wordCounter{}, 20)
	if err != nil {
		t.Fatal(err)
	}
	got, err := c.ChunkPages(doc)
	if err != nil {
		t.Fatal(err)
	}
	again, err := c.ChunkPages(doc)
	if err != nil || !reflect.DeepEqual(got, again) {
		t.Fatal("unstable IDs or chunks")
	}
	var found bool
	for _, chunk := range got {
		if chunk.TokenCount > 20 || chunk.Type != PreambleChunk || chunk.ArticleNumber != "" || chunk.ClauseNumber != "" || chunk.PageFrom != chunk.PageTo || (chunk.PageFrom != 1 && chunk.PageFrom != 3) {
			t.Fatalf("invalid chunk: %+v", chunk)
		}
		if chunk.PageFrom == 3 && strings.Contains(chunk.Content, "2. Cẩm Lệ 34") {
			found = true
		}
	}
	if !found {
		t.Fatal("table row missing")
	}
}
