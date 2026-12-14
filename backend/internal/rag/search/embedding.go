//Chuyển câu hỏi sang vector db cùng embedding model 
package search

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

const embeddingModel = "gemini-embedding-2"

func embedQuery(ctx context.Context, q, key string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 14*time.Second)
	defer cancel()
	key = strings.TrimSpace(key)
	if key == "" {
		return "", errors.New("thiếu GOOGLE_API_KEY")
	}
	// Dùng cùng endpoint batch với importer, nhưng chỉ gửi một câu hỏi.
	payload := map[string]any{"requests": []map[string]any{{
		"model": "models/" + embeddingModel,
		"content": map[string]any{"parts": []map[string]string{{
			"text": "task: question answering | query: " + q,
		}}},
		"embedContentConfig": map[string]int{"outputDimensionality": 1536},
	}}}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	url := "https://generativelanguage.googleapis.com/v1beta/models/" +
		embeddingModel + ":batchEmbedContents"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", key)

	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()

	var out struct {
		Embeddings []struct {
			Values []float32 `json:"values"`
		} `json:"embeddings"`
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		return "", fmt.Errorf("đọc phản hồi Gemini: %w", err)
	}
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("Gemini HTTP %d: %s", res.StatusCode, out.Error.Message)
	}
	if len(out.Embeddings) != 1 || len(out.Embeddings[0].Values) != 1536 {
		return "", errors.New("Gemini không trả đúng một vector 1536 chiều")
	}

	// [0.1,0.2,...] là chuỗi mà PostgreSQL sẽ cast sang vector.
	raw, err := json.Marshal(out.Embeddings[0].Values)
	return string(raw), err
}
