package rag_embed

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

type chunkFile struct {
	Source     string  `json:"source"`
	DocumentID string  `json:"document_id"`
	ChunkCount int     `json:"chunk_count"`
	Chunks     []chunk `json:"chunks"`
}

type chunk struct {
	ID            string `json:"id"`
	DocumentID    string `json:"document_id"`
	ArticleNumber string `json:"article_number"`
	ArticleTitle  string `json:"article_title"`
	ClauseNumber  string `json:"clause_number"`
	PointFrom     string `json:"point_from"`
	PointTo       string `json:"point_to"`
	Type          string `json:"type"`
	Content       string `json:"content"`
	EmbeddingText string `json:"embedding_text"`
	TokenCount    int    `json:"token_count"`
	PageFrom      int    `json:"page_from"`
	PageTo        int    `json:"page_to"`
}

type preparedChunk struct {
	Chunk                chunk
	ContentSHA256        string
	EmbeddingInputSHA256 string
}

func embeddingInputSHA256(item chunk) string {
	recipe := strings.Join([]string{
		"recipe=" + embeddingRecipeVersion,
		"model=" + embeddingModel,
		"dimensions=" + strconv.Itoa(embeddingDimensions),
		"input=" + documentEmbeddingInput(item),
	}, "\x00")

	return hashText(recipe)
}
func documentEmbeddingInput(item chunk) string {
	title := strings.TrimSpace(item.ArticleTitle)
	if title == "" {
		title = "none"
	}
	return "title: " + title + " | text: " + item.EmbeddingText
}

func readChunkFile(path string) (chunkFile, error) {
	file, err := os.Open(path)
	if err != nil {
		return chunkFile{}, err
	}
	defer file.Close()

	decoder := json.NewDecoder(file)
	decoder.DisallowUnknownFields()

	var payload chunkFile

	if err := decoder.Decode(&payload); err != nil {
		return chunkFile{}, err
	}

	var extra any

	err = decoder.Decode(&extra)
	if err == nil {
		return chunkFile{}, errors.New(
			"chunks file contains multiple JSON values",
		)
	}

	if !errors.Is(err, io.EOF) {
		return chunkFile{}, fmt.Errorf(
			"decode trailing JSON: %w",
			err,
		)
	}

	return payload, nil
}

func prepareChunks(payload chunkFile) ([]preparedChunk, error) {
	if strings.TrimSpace(payload.DocumentID) == "" {
		return nil, errors.New("document_id is required")
	}

	if payload.ChunkCount != len(payload.Chunks) {
		return nil, fmt.Errorf(
			"chunk_count=%d but chunks contains %d items",
			payload.ChunkCount,
			len(payload.Chunks),
		)
	}

	if len(payload.Chunks) == 0 {
		return nil, errors.New("chunks file is empty")
	}

	seen := make(map[string]struct{}, len(payload.Chunks))
	prepared := make([]preparedChunk, 0, len(payload.Chunks))

	for index, item := range payload.Chunks {
		if strings.TrimSpace(item.ID) == "" {
			return nil, fmt.Errorf(
				"chunks[%d].id is required",
				index,
			)
		}

		if _, exists := seen[item.ID]; exists {
			return nil, fmt.Errorf(
				"duplicate chunk id %q",
				item.ID,
			)
		}

		seen[item.ID] = struct{}{}

		if item.DocumentID != payload.DocumentID {
			return nil, fmt.Errorf(
				"chunk %q belongs to document %q, expected %q",
				item.ID,
				item.DocumentID,
				payload.DocumentID,
			)
		}

		if strings.TrimSpace(item.Content) == "" {
			return nil, fmt.Errorf(
				"chunk %q has empty content",
				item.ID,
			)
		}

		if strings.TrimSpace(item.EmbeddingText) == "" {
			return nil, fmt.Errorf(
				"chunk %q has empty embedding_text",
				item.ID,
			)
		}

		if item.TokenCount <= 0 {
			return nil, fmt.Errorf(
				"chunk %q has invalid token_count",
				item.ID,
			)
		}
		if (item.PageFrom == 0) != (item.PageTo == 0) {
			return nil, fmt.Errorf(
				"chunk %q must contain both page_from and page_to",
				item.ID,
			)
		}

		if item.PageFrom < 0 || item.PageTo < item.PageFrom {
			return nil, fmt.Errorf(
				"chunk %q has invalid page range %d-%d",
				item.ID,
				item.PageFrom,
				item.PageTo,
			)
		}

		prepared = append(prepared, preparedChunk{
			Chunk:                item,
			ContentSHA256:        hashText(item.EmbeddingText),
			EmbeddingInputSHA256: embeddingInputSHA256(item),
		})
	}

	return prepared, nil
}

func hashText(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func partitionChunks(
	chunks []preparedChunk,
	existingHashes map[string]string,
) (pending, reused []preparedChunk) {
	for _, item := range chunks {
		existingHash, exists := existingHashes[item.Chunk.ID]

		if exists &&
			existingHash != "" &&
			existingHash == item.EmbeddingInputSHA256 {
			reused = append(reused, item)
			continue
		}

		pending = append(pending, item)
	}

	return pending, reused
}
