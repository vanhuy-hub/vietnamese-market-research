package chunker

import (
	"errors"
	"fmt"
	"strings"

	"app/internal/rag/legal"
)

type TokenCounter interface {
	Count(text string) (int, error)
}

type ChunkType string

const (
	PreambleChunk   ChunkType = "preamble"
	ArticleChunk    ChunkType = "article"
	ClauseChunk     ChunkType = "clause"
	PointGroupChunk ChunkType = "point_group"
	ArticleFragment ChunkType = "article_fragment"
	ClauseFragment  ChunkType = "clause_fragment"
	PointFragment   ChunkType = "point_fragment"
)

type Chunk struct {
	ID            string    `json:"id"`
	DocumentID    string    `json:"document_id"`
	ArticleNumber string    `json:"article_number,omitempty"`
	ArticleTitle  string    `json:"article_title,omitempty"`
	ClauseNumber  string    `json:"clause_number,omitempty"`
	PointFrom     string    `json:"point_from,omitempty"`
	PointTo       string    `json:"point_to,omitempty"`
	Type          ChunkType `json:"type"`
	Content       string    `json:"content"`
	EmbeddingText string    `json:"embedding_text"`
	TokenCount    int       `json:"token_count"`
	PageFrom      int       `json:"page_from,omitempty"`
	PageTo        int       `json:"page_to,omitempty"`
}
type LegalChunker struct {
	counter   TokenCounter
	maxTokens int
}

type chunkMetadata struct {
	DocumentID    string
	ArticleNumber string
	ArticleTitle  string
	ClauseNumber  string
	PointFrom     string
	PointTo       string
	Type          ChunkType
	PageFrom      int
	PageTo        int
}

func NewLegalChunker(
	counter TokenCounter,
	maxTokens int,
) (*LegalChunker, error) {
	if counter == nil {
		return nil, errors.New("token counter is required")
	}

	if maxTokens <= 0 {
		return nil, errors.New("max tokens must be greater than zero")
	}

	return &LegalChunker{
		counter:   counter,
		maxTokens: maxTokens,
	}, nil
}

func (chunker *LegalChunker) ChunkDocument(
	document legal.Document,
) ([]Chunk, error) {
	var chunks []Chunk

	documentContext := buildDocumentContext(document)

	if strings.TrimSpace(document.Preamble) != "" {
		pageFrom, pageTo := sourcePageRange(document, document.PreambleStart, document.PreambleEnd)
		preambleChunks, err := chunker.fallbackChunks(
			chunkMetadata{
				DocumentID: document.ID,
				Type:       PreambleChunk,
				PageFrom:   pageFrom,
				PageTo:     pageTo,
			},
			documentContext,
			document.Preamble,
		)
		if err != nil {
			return nil, fmt.Errorf("chunk document preamble: %w", err)
		}

		chunks = append(chunks, preambleChunks...)
	}

	for _, article := range document.Articles {
		articleChunks, err := chunker.chunkArticle(
			document,
			article,
		)
		if err != nil {
			return nil, fmt.Errorf(
				"chunk article %s: %w",
				article.Number,
				err,
			)
		}

		chunks = append(chunks, articleChunks...)
	}

	if len(chunks) == 0 {
		return nil, errors.New("chunker produced no chunks")
	}

	for index := range chunks {
		chunks[index].ID = fmt.Sprintf(
			"%s-chunk-%04d",
			document.ID,
			index+1,
		)
	}

	return chunks, nil
}

func (chunker *LegalChunker) chunkArticle(
	document legal.Document,
	article legal.Article,
) ([]Chunk, error) {
	documentContext := buildDocumentContext(document)

	pageFrom, pageTo := sourcePageRange(
		document,
		article.SourceStart,
		article.SourceEnd,
	)

	articleMetadata := chunkMetadata{
		DocumentID:    document.ID,
		ArticleNumber: article.Number,
		ArticleTitle:  article.Title,
		Type:          ArticleChunk,
		PageFrom:      pageFrom,
		PageTo:        pageTo,
	}

	fits, _, err := chunker.fits(
		documentContext,
		article.RawText,
	)
	if err != nil {
		return nil, err
	}

	if fits {
		chunk, err := chunker.makeChunk(
			articleMetadata,
			documentContext,
			article.RawText,
		)
		if err != nil {
			return nil, err
		}

		return []Chunk{chunk}, nil
	}

	articleContext := buildArticleContext(document, article)

	if len(article.Clauses) == 0 {
		articleMetadata.Type = ArticleFragment

		content := article.Body
		if strings.TrimSpace(content) == "" {
			content = article.RawText
		}

		return chunker.fallbackChunks(
			articleMetadata,
			articleContext,
			content,
		)
	}

	clauseContext := append([]string{}, articleContext...)
	var chunks []Chunk

	if strings.TrimSpace(article.Intro) != "" {
		candidate := append(append([]string{}, clauseContext...), article.Intro)
		hasRoom, err := chunker.contextHasRoom(candidate, chunker.contentReserve())
		if err != nil {
			return nil, err
		}
		if hasRoom {
			clauseContext = candidate
		} else {
			introMetadata := articleMetadata
			introMetadata.Type = ArticleFragment
			introChunks, err := chunker.fallbackChunks(introMetadata, articleContext, article.Intro)
			if err != nil {
				return nil, fmt.Errorf("chunk article introduction: %w", err)
			}
			chunks = append(chunks, introChunks...)
		}
	}

	for _, clause := range article.Clauses {
		clauseChunks, err := chunker.chunkClause(
			document,
			article,
			clause,
			clauseContext,
		)
		if err != nil {
			return nil, fmt.Errorf(
				"chunk clause %s: %w",
				clause.Number,
				err,
			)
		}

		chunks = append(chunks, clauseChunks...)
	}

	return chunks, nil
}

func (chunker *LegalChunker) chunkClause(
	document legal.Document,
	article legal.Article,
	clause legal.Clause,
	context []string,
) ([]Chunk, error) {
	pageFrom, pageTo := sourcePageRange(document, clause.SourceStart, clause.SourceEnd)
	metadata := chunkMetadata{
		PageFrom:      pageFrom,
		PageTo:        pageTo,
		DocumentID:    document.ID,
		ArticleNumber: article.Number,
		ArticleTitle:  article.Title,
		ClauseNumber:  clause.Number,
		Type:          ClauseChunk,
	}

	fits, _, err := chunker.fits(context, clause.RawText)
	if err != nil {
		return nil, err
	}

	if fits {
		chunk, err := chunker.makeChunk(
			metadata,
			context,
			clause.RawText,
		)
		if err != nil {
			return nil, err
		}

		return []Chunk{chunk}, nil
	}

	if len(clause.Points) == 0 {
		metadata.Type = ClauseFragment

		return chunker.fallbackChunks(
			metadata,
			context,
			clause.RawText,
		)
	}

	// An introduction is legal content, not just a repeated embedding prefix.
	minimalContext := append(buildArticleContext(document, article), "Khoản "+clause.Number+".")
	pointContext, err := chunker.boundedContext(metadata, minimalContext)
	if err != nil {
		return nil, err
	}

	var chunks []Chunk
	if intro := strings.TrimSpace(clause.Intro); intro != "" {
		candidate := append(append([]string{}, pointContext...), intro)
		hasRoom, err := chunker.contextHasRoom(candidate, chunker.contentReserve())
		if err != nil {
			return nil, err
		}
		if hasRoom {
			pointContext = candidate
		} else {
			introMetadata := metadata
			introMetadata.Type = ClauseFragment
			chunks, err = chunker.fallbackChunks(introMetadata, pointContext, intro)
			if err != nil {
				return nil, fmt.Errorf("chunk clause introduction: %w", err)
			}
		}
	}

	pointChunks, err := chunker.chunkPointGroups(metadata, pointContext, clause.Points)
	if err != nil {
		return nil, err
	}
	return append(chunks, pointChunks...), nil
}

func (chunker *LegalChunker) contentReserve() int {
	return min(256, max(1, chunker.maxTokens/4))
}

func (chunker *LegalChunker) boundedContext(metadata chunkMetadata, context []string) ([]string, error) {
	var citations []string
	if metadata.ArticleNumber != "" {
		citations = append(citations, "Điều "+metadata.ArticleNumber+".")
	}
	if metadata.ClauseNumber != "" {
		citations = append(citations, "Khoản "+metadata.ClauseNumber+".")
	}
	compact := append([]string{"Văn bản: " + metadata.DocumentID}, citations...)

	for _, candidate := range [][]string{context, compact, citations, nil} {
		ok, err := chunker.contextHasRoom(candidate, chunker.contentReserve())
		if err != nil {
			return nil, err
		}
		if ok {
			return candidate, nil
		}
	}
	return nil, errors.New("token limit leaves no room for content")
}

func (chunker *LegalChunker) contextHasRoom(
	context []string,
	reserveTokens int,
) (bool, error) {
	text := buildEmbeddingText(context, "")

	count, err := chunker.counter.Count(text)
	if err != nil {
		return false, fmt.Errorf("count context tokens: %w", err)
	}

	return count+reserveTokens <= chunker.maxTokens, nil
}
func (chunker *LegalChunker) chunkPointGroups(
	baseMetadata chunkMetadata,
	context []string,
	points []legal.Point,
) ([]Chunk, error) {
	var chunks []Chunk
	var current []legal.Point

	for _, point := range points {
		candidate := make(
			[]legal.Point,
			0,
			len(current)+1,
		)

		candidate = append(candidate, current...)
		candidate = append(candidate, point)

		candidateText := joinPoints(candidate)

		fits, _, err := chunker.fits(
			context,
			candidateText,
		)
		if err != nil {
			return nil, err
		}

		if fits {
			current = candidate
			continue
		}

		if len(current) > 0 {
			chunk, err := chunker.makePointGroup(
				baseMetadata,
				context,
				current,
			)
			if err != nil {
				return nil, err
			}

			chunks = append(chunks, chunk)
			current = nil
		}

		singleFits, _, err := chunker.fits(
			context,
			point.RawText,
		)
		if err != nil {
			return nil, err
		}

		if singleFits {
			current = []legal.Point{point}
			continue
		}

		pointMetadata := baseMetadata
		pointMetadata.Type = PointFragment
		pointMetadata.PointFrom = point.Label
		pointMetadata.PointTo = point.Label

		pointChunks, err := chunker.fallbackChunks(
			pointMetadata,
			context,
			point.RawText,
		)
		if err != nil {
			return nil, err
		}

		chunks = append(chunks, pointChunks...)
	}

	if len(current) > 0 {
		chunk, err := chunker.makePointGroup(
			baseMetadata,
			context,
			current,
		)
		if err != nil {
			return nil, err
		}

		chunks = append(chunks, chunk)
	}

	return chunks, nil
}

func (chunker *LegalChunker) makePointGroup(
	baseMetadata chunkMetadata,
	context []string,
	points []legal.Point,
) (Chunk, error) {
	metadata := baseMetadata
	metadata.Type = PointGroupChunk
	metadata.PointFrom = points[0].Label
	metadata.PointTo = points[len(points)-1].Label

	return chunker.makeChunk(
		metadata,
		context,
		joinPoints(points),
	)
}

func (chunker *LegalChunker) fallbackChunks(
	metadata chunkMetadata,
	context []string,
	content string,
) ([]Chunk, error) {
	context, err := chunker.boundedContext(metadata, context)
	if err != nil {
		return nil, err
	}
	pieces, err := chunker.splitContent(context, content)
	if err != nil {
		return nil, err
	}

	chunks := make([]Chunk, 0, len(pieces))

	for _, piece := range pieces {
		chunk, err := chunker.makeChunk(
			metadata,
			context,
			piece,
		)
		if err != nil {
			return nil, err
		}

		chunks = append(chunks, chunk)
	}

	return chunks, nil
}

func (chunker *LegalChunker) splitContent(
	context []string,
	content string,
) ([]string, error) {
	content = strings.TrimSpace(content)
	if content == "" {
		return nil, errors.New("cannot split empty content")
	}

	fits, _, err := chunker.fits(context, content)
	if err != nil {
		return nil, err
	}

	if fits {
		return []string{content}, nil
	}

	paragraphs := nonEmptyParts(
		strings.Split(content, "\n\n"),
	)

	var pieces []string
	var current string

	for _, paragraph := range paragraphs {
		paragraphFits, _, err := chunker.fits(
			context,
			paragraph,
		)
		if err != nil {
			return nil, err
		}

		if !paragraphFits {
			if current != "" {
				pieces = append(pieces, current)
				current = ""
			}

			wordPieces, err := chunker.splitByWords(
				context,
				paragraph,
			)
			if err != nil {
				return nil, err
			}

			pieces = append(pieces, wordPieces...)
			continue
		}

		candidate := paragraph
		if current != "" {
			candidate = current + "\n\n" + paragraph
		}

		candidateFits, _, err := chunker.fits(
			context,
			candidate,
		)
		if err != nil {
			return nil, err
		}

		if candidateFits {
			current = candidate
			continue
		}

		pieces = append(pieces, current)
		current = paragraph
	}

	if current != "" {
		pieces = append(pieces, current)
	}

	return pieces, nil
}

func (chunker *LegalChunker) splitByWords(
	context []string,
	content string,
) ([]string, error) {
	words := strings.Fields(content)
	if len(words) == 0 {
		return nil, errors.New("cannot split content without words")
	}

	var pieces []string
	var current string

	for _, word := range words {
		candidate := word
		if current != "" {
			candidate = current + " " + word
		}

		fits, _, err := chunker.fits(context, candidate)
		if err != nil {
			return nil, err
		}

		if fits {
			current = candidate
			continue
		}

		if current != "" {
			pieces = append(pieces, current)
			current = ""
		}

		wordFits, _, err := chunker.fits(context, word)
		if err != nil {
			return nil, err
		}

		if wordFits {
			current = word
			continue
		}

		runePieces, err := chunker.splitByRunes(
			context,
			word,
		)
		if err != nil {
			return nil, err
		}

		pieces = append(pieces, runePieces...)
	}

	if current != "" {
		pieces = append(pieces, current)
	}

	return pieces, nil
}

func (chunker *LegalChunker) splitByRunes(
	context []string,
	content string,
) ([]string, error) {
	var pieces []string
	var current string

	for _, value := range []rune(content) {
		candidate := current + string(value)

		fits, _, err := chunker.fits(context, candidate)
		if err != nil {
			return nil, err
		}

		if fits {
			current = candidate
			continue
		}

		if current != "" {
			pieces = append(pieces, current)
			current = ""
		}

		singleFits, _, err := chunker.fits(
			context,
			string(value),
		)
		if err != nil {
			return nil, err
		}

		if !singleFits {
			return nil, errors.New(
				"chunk context alone exceeds token limit",
			)
		}

		current = string(value)
	}

	if current != "" {
		pieces = append(pieces, current)
	}

	return pieces, nil
}

func (chunker *LegalChunker) makeChunk(
	metadata chunkMetadata,
	context []string,
	content string,
) (Chunk, error) {
	embeddingText := buildEmbeddingText(context, content)

	tokenCount, err := chunker.counter.Count(embeddingText)
	if err != nil {
		return Chunk{}, fmt.Errorf("count chunk tokens: %w", err)
	}

	if tokenCount > chunker.maxTokens {
		return Chunk{}, fmt.Errorf(
			"chunk contains %d tokens, maximum is %d",
			tokenCount,
			chunker.maxTokens,
		)
	}

	return Chunk{
		DocumentID:    metadata.DocumentID,
		ArticleNumber: metadata.ArticleNumber,
		ArticleTitle:  metadata.ArticleTitle,
		ClauseNumber:  metadata.ClauseNumber,
		PointFrom:     metadata.PointFrom,
		PointTo:       metadata.PointTo,
		Type:          metadata.Type,
		Content:       strings.TrimSpace(content),
		EmbeddingText: embeddingText,
		TokenCount:    tokenCount,
		PageFrom:      metadata.PageFrom,
		PageTo:        metadata.PageTo,
	}, nil
}

func (chunker *LegalChunker) fits(
	context []string,
	content string,
) (bool, int, error) {
	embeddingText := buildEmbeddingText(context, content)

	count, err := chunker.counter.Count(embeddingText)
	if err != nil {
		return false, 0, fmt.Errorf("count tokens: %w", err)
	}

	return count <= chunker.maxTokens, count, nil
}

func buildDocumentContext(
	document legal.Document,
) []string {
	label := strings.TrimSpace(document.Title)

	if document.Number != "" {
		if label != "" {
			label += " số " + document.Number
		} else {
			label = document.Number
		}
	}

	if label == "" {
		label = document.ID
	}

	return []string{"Văn bản: " + label}
}

func buildArticleContext(
	document legal.Document,
	article legal.Article,
) []string {
	context := buildDocumentContext(document)

	heading := "Điều " + article.Number + "."
	if article.Title != "" {
		heading += " " + article.Title
	}

	return append(context, heading)
}

func buildEmbeddingText(
	context []string,
	content string,
) string {
	parts := make([]string, 0, len(context)+1)

	for _, value := range context {
		value = strings.TrimSpace(value)
		if value != "" {
			parts = append(parts, value)
		}
	}

	content = strings.TrimSpace(content)
	if content != "" {
		parts = append(parts, content)
	}

	return strings.Join(parts, "\n\n")
}

func joinPoints(points []legal.Point) string {
	values := make([]string, 0, len(points))

	for _, point := range points {
		values = append(values, point.RawText)
	}

	return strings.Join(values, "\n")
}

func nonEmptyParts(values []string) []string {
	result := make([]string, 0, len(values))

	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			result = append(result, value)
		}
	}

	return result
}

func sourcePageRange(
	document legal.Document,
	start int,
	end int,
) (int, int) {
	if end <= start {
		return 0, 0
	}

	pageFrom := 0
	pageTo := 0

	for _, page := range document.Pages {
		overlaps := page.StartOffset < end &&
			page.EndOffset > start

		if !overlaps {
			continue
		}

		if pageFrom == 0 || page.Number < pageFrom {
			pageFrom = page.Number
		}

		if page.Number > pageTo {
			pageTo = page.Number
		}
	}

	return pageFrom, pageTo
}
