package llm

import (
	"context"
	"fmt"
	"strings"

	"app/internal/rag/search"
)

type Gemini struct {
	key   string
	model string
}

func NewGemini(key, model string) *Gemini {
	return &Gemini{key: strings.TrimSpace(key), model: strings.TrimSpace(model)}
}

// Dùng lại search.Generate để cùng 1 cơ chế gọi gemini
func (g *Gemini) Compose(
	ctx context.Context, question, asOf string, grounding search.Result,
) (search.Answer, error) {
	switch grounding.AnswerMode {
	case search.AnswerTemplate, search.AnswerExtract:
		return search.BuildDirectAnswer(question, grounding)
	case search.AnswerGenerate:
		if g.key == "" || g.model == "" {
			return search.Answer{Status: "lookup_only"}, nil
		}
		return search.Generate(ctx, question, asOf, g.key, g.model, grounding)
	case search.AnswerNone:
		return search.Answer{Status: "lookup_only"}, nil
	default:
		return search.Answer{}, fmt.Errorf("RAG trả answer mode không hợp lệ: %q", grounding.AnswerMode)
	}
}
