package mcpagent

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type Engine struct {
	model   *gemini
	session *mcp.ClientSession
	tools   []declaration
}

type TurnContext struct {
	VerifiedScope []string `json:"verified_scope,omitempty"`
	BoundaryCode string `json:"boundary_code,omitempty"`
	PriorQuestions []string `json:"prior_questions,omitempty"`
	Pending        string   `json:"pending_clarification,omitempty"`
}

type PrepareSources func([]Evidence) (sources []Evidence, notes []string)

func New(ctx context.Context, session *mcp.ClientSession,
	key, model string, noTimeout bool, allow map[string]bool,
) (*Engine, error) {
	catalog, err := loadCatalog(ctx, session)
	if err != nil {
		return nil, err
	}
	if allow != nil {
		selected := make([]declaration, 0, len(allow))
		for _, t := range catalog {
			if allow[t.Name] {
				selected = append(selected, t)
			}
		}
		catalog = selected
		if len(catalog) != len(allow) {
			return nil, errors.New("thiếu tool trong catalog MCP")
		}
	}
	return &Engine{
		model:   &gemini{key: key, model: model, noTimeout: noTimeout},
		session: session, tools: catalog,
	}, nil
}

func (e *Engine) Catalog() []declaration { return e.tools }

func (e *Engine) Run(ctx context.Context, question string,
	turn TurnContext, trace bool, prepare PrepareSources,
) (Answer, []Evidence, error) {
	return askWithContext(ctx, e.model, e.session, e.tools, question, turn, trace, prepare)
}

func planningJSON(question string, turn TurnContext) string {
	raw, _ := json.Marshal(struct {
		Question string      `json:"question"`
		Context  TurnContext `json:"context"`
	}{question, turn})
	return string(raw)
}
