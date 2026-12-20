package mcpserver

import (
	"context"
	"errors"
	"time"

	"app/internal/assistant/tools"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Preserve the pre-existing MCP name and result shape for external clients.
type MCPIndicator struct {
	ID int64 `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
	Domain string `json:"domain"`
	Description string `json:"description"`
	DefaultUnit string `json:"default_unit"`
	HigherIsBetter *bool `json:"higher_is_better,omitempty"`
}

func registerLegacyIndicator(s *mcp.Server, def *tools.GetIndicatorDefinitionTool) {
	mcp.AddTool(s, &mcp.Tool{
		Name: "get_economic_indicator",
		Description: "Tên tương thích với client cũ: chỉ trả định nghĩa, không trả số quan sát. Nên dùng get_indicator_definition để có cả nguồn.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in tools.GetIndicatorDefinitionInput) (*mcp.CallToolResult, MCPIndicator, error) {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		result, err := def.Execute(ctx, in)
		if err != nil { return nil, MCPIndicator{}, errors.New("không tra được định nghĩa chỉ tiêu") }
		x := result.Indicator
		return nil, MCPIndicator{ID:x.ID, Code:x.Code, Name:x.Name, Domain:x.Domain, Description:x.Description, DefaultUnit:x.DefaultUnit, HigherIsBetter:x.HigherIsBetter}, nil
	})
}
