package mcpagent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

type gemini struct {
	key       string
	model     string
	noTimeout bool
	breaker providerBreaker
}

type declaration struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Schema      any    `json:"parametersJsonSchema"`
}

type geminiTool struct {
	Declarations []declaration `json:"functionDeclarations"`
}

type generation struct {
	System   content           `json:"systemInstruction"`
	Contents []json.RawMessage `json:"contents"`
	Tools    []geminiTool      `json:"tools,omitempty"`
	Config   generationConfig  `json:"generationConfig"`
}

type generationConfig struct {
	MIME      string `json:"responseMimeType,omitempty"`
	MaxOutput int    `json:"maxOutputTokens"`
}

type content struct {
	Role  string `json:"role,omitempty"`
	Parts []part `json:"parts"`
}

type part struct {
	Text     string            `json:"text,omitempty"`
	Thought  bool              `json:"thought,omitempty"`
	Call     *functionCall     `json:"functionCall,omitempty"`
	Response *functionResponse `json:"functionResponse,omitempty"`
}

type functionCall struct {
	Name string          `json:"name"`
	Args json.RawMessage `json:"args"`
	ID   string          `json:"id,omitempty"`
}

type functionResponse struct {
	Name   string         `json:"name"`
	Result map[string]any `json:"response"`
	ID     string         `json:"id,omitempty"`
}

type candidate struct {
	Content json.RawMessage `json:"content"`
	Finish  string          `json:"finishReason"`
}

var modelPattern = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9._-]{0,99}$")
var clientHTTP = &http.Client{
	Timeout: 30 * time.Second,
	// Keep the API key on the single intended HTTPS endpoint.
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func (g *gemini) generate(ctx context.Context, request generation) (out candidate, err error) {
	if !g.breaker.start(time.Now()){return candidate{},errors.New("Gemini temporarily unavailable")}
	defer func(){g.breaker.finish(time.Now(),err)}()
	model := strings.TrimPrefix(strings.TrimSpace(g.model), "models/")
	if !modelPattern.MatchString(model) || strings.Contains(strings.ToLower(model), "embedding") {
		return candidate{}, errors.New("chọn Gemini model sinh văn bản có function calling, không dùng embedding model")
	}
	body, err := json.Marshal(request)
	if err != nil {
		return candidate{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://generativelanguage.googleapis.com/v1beta/models/"+model+":generateContent", bytes.NewReader(body))
	if err != nil {
		return candidate{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", g.key)
	httpClient := clientHTTP
	if g.noTimeout {
		unlimited := *clientHTTP
		unlimited.Timeout = 0
		httpClient = &unlimited
	}
	res, err := httpClient.Do(req)
	if err != nil {
		return candidate{}, fmt.Errorf("gọi Gemini: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusTooManyRequests {
		return candidate{}, providerHTTPError(429)
	}
	if res.StatusCode != http.StatusOK {
		return candidate{}, providerHTTPError(res.StatusCode)
	}
	const maxResponse = 1 << 20
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxResponse+1))
	if err != nil {
		return candidate{}, err
	}
	if len(raw) > maxResponse {
		return candidate{}, errors.New("Gemini trả kết quả quá lớn")
	}
	var payload struct {
		Candidates []candidate `json:"candidates"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return candidate{}, errors.New("Gemini trả JSON không hợp lệ")
	}
	if len(payload.Candidates) == 0 {
		return candidate{}, errors.New("Gemini không trả candidate")
	}
	c := payload.Candidates[0]
	if c.Finish != "" && c.Finish != "STOP" {
		return candidate{}, fmt.Errorf("Gemini dừng với finishReason=%s", c.Finish)
	}
	if len(c.Content) == 0 {
		return candidate{}, errors.New("Gemini không trả nội dung")
	}
	return c, nil
}
