package mcpagent

import (
	"context"
	"errors"
)

// RunWithTools narrows this turn only. The full catalog stays immutable and
// every selected tool is still checked by runTool before executing.
func (e *Engine) RunWithTools(ctx context.Context, question string, turn TurnContext,
	trace bool, prepare PrepareSources, allow map[string]bool,
) (Answer, []Evidence, error) {
	if allow == nil { return e.Run(ctx,question,turn,trace,prepare) }
	selected := make([]declaration,0,len(allow))
	for _, tool := range e.tools {
		if allow[tool.Name] { selected = append(selected,tool) }
	}
	if len(selected)==0 { return Answer{},nil,errors.New("không có công cụ đã đăng ký cho lượt này") }
	return askWithContext(ctx,e.model,e.session,selected,question,turn,trace,prepare)
}
