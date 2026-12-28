package chunker

import (
	"app/internal/rag/legal"
	"errors"
	"fmt"
	"strings"
)

// ChunkPages is the opt-in path for decisions with large tables and appendices.
// Existing preamble type represents page-only passages, not asserted provisions.
func (chunker *LegalChunker) ChunkPages(document legal.Document) ([]Chunk, error) {
	if len(document.Pages) == 0 {
		return nil, errors.New("page spans required for page chunks")
	}
	var out []Chunk
	lastPage, lastEnd := 0, 0
	for _, page := range document.Pages {
		if page.Number <= lastPage || page.StartOffset < lastEnd || page.EndOffset < page.StartOffset || page.EndOffset > len(document.Text) {
			return nil, fmt.Errorf("invalid page span: %d", page.Number)
		}
		lastPage, lastEnd = page.Number, page.EndOffset
		content := strings.TrimSpace(document.Text[page.StartOffset:page.EndOffset])
		if content == "" {
			continue
		}
		md := chunkMetadata{DocumentID: document.ID, Type: PreambleChunk, PageFrom: page.Number, PageTo: page.Number}
		context, err := chunker.boundedContext(md, append(buildDocumentContext(document), fmt.Sprintf("Trang PDF: %d", page.Number)))
		if err != nil {
			return nil, err
		}
		var parts []string
		current := ""
		// Preserve extracted table rows. Fall back to word/rune splitting only
		// for an individual line that exceeds the available token budget.
		for _, line := range strings.Split(content, "\n") {
			candidate := line
			if current != "" {
				candidate = current + "\n" + line
			}
			ok, _, err := chunker.fits(context, candidate)
			if err != nil {
				return nil, err
			}
			if ok {
				current = candidate
				continue
			}
			if strings.TrimSpace(current) != "" {
				parts = append(parts, current)
			}
			current = ""
			if strings.TrimSpace(line) == "" {
				continue
			}
			ok, _, err = chunker.fits(context, line)
			if err != nil {
				return nil, err
			}
			if ok {
				current = line
				continue
			}
			pieces, err := chunker.splitByWords(context, line)
			if err != nil {
				return nil, fmt.Errorf("page %d: %w", page.Number, err)
			}
			parts = append(parts, pieces...)
		}
		if strings.TrimSpace(current) != "" {
			parts = append(parts, current)
		}
		for i, part := range parts {
			c, err := chunker.makeChunk(md, context, part)
			if err != nil {
				return nil, fmt.Errorf("page %d: %w", page.Number, err)
			}
			c.ID = fmt.Sprintf("%s-page-%06d-part-%04d", document.ID, page.Number, i+1)
			out = append(out, c)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("page chunker produced no chunks")
	}
	return out, nil
}
