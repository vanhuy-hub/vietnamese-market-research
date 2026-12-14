package rag_embed

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

const (
	embeddingModel         = "gemini-embedding-2"
	embeddingDimensions    = 1536
	embeddingRecipeVersion = "legal-document-v1"
)

type geminiEmbeddingClient struct {
	apiKey     string
	httpClient *http.Client
}

func (c *geminiEmbeddingClient) Embed(
	ctx context.Context, inputs []string,
) ([][]float32, error) {
	type part struct {
		Text string `json:"text"`
	}
	type content struct {
		Parts []part `json:"parts"`
	}
	type config struct {
		OutputDimensionality int `json:"outputDimensionality"`
	}
	type request struct {
		Model   string  `json:"model"`
		Content content `json:"content"`
		Config  config  `json:"embedContentConfig"`
	}
	if len(inputs) == 0 {
		return nil, nil
	}

	model := "models/" + embeddingModel
	payload := struct {
		Requests []request `json:"requests"`
	}{Requests: make([]request, 0, len(inputs))}
	for _, input := range inputs {
		payload.Requests = append(payload.Requests, request{
			Model:   model,
			Content: content{Parts: []part{{Text: input}}},
			Config:  config{OutputDimensionality: embeddingDimensions},
		})
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("encode Gemini request: %w", err)
	}
	endpoint := "https://generativelanguage.googleapis.com/v1beta/" +
		model + ":batchEmbedContents"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create Gemini request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", c.apiKey)

	res, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("call Gemini: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		detail, _ := io.ReadAll(io.LimitReader(res.Body, 2048))
		return nil, fmt.Errorf("Gemini HTTP %d: %s", res.StatusCode, strings.TrimSpace(string(detail)))
	}

	var result struct {
		Embeddings []struct {
			Values []float32 `json:"values"`
		} `json:"embeddings"`
	}
	if err := json.NewDecoder(res.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode Gemini response: %w", err)
	}
	if len(result.Embeddings) != len(inputs) {
		return nil, fmt.Errorf("Gemini returned %d vectors for %d inputs",
			len(result.Embeddings), len(inputs))
	}
	vectors := make([][]float32, len(inputs))
	for i, entry := range result.Embeddings {
		if len(entry.Values) != embeddingDimensions {
			return nil, fmt.Errorf("Gemini vector %d: got %d dimensions, want %d",
				i, len(entry.Values), embeddingDimensions)
		}
		vectors[i] = entry.Values
	}
	return vectors, nil
}
