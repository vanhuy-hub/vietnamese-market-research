package main

import (
	"app/internal/config"
	"app/internal/platform/database"
	"app/internal/repositories"
	"app/internal/services"
	"fmt"
	"log"
	"time"

	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type GetIndicatorInput struct {
	IndicatorCode string `json:"indicator_code" jsonschema:"indicator code"`
}

type MCPIndicator struct {
	ID             int64  `json:"id"`
	Code           string `json:"code"`
	Name           string `json:"name"`
	Domain         string `json:"domain"`
	Description    string `json:"description"`
	DefaultUnit    string `json:"default_unit"`
	HigherIsBetter *bool  `json:"higher_is_better,omitempty"`
}

func getEconomicIndicator(
	ctx context.Context,
	_ *mcp.CallToolRequest,
	input GetIndicatorInput,
) (*mcp.CallToolResult, MCPIndicator, error) {
	queryCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	cfg, err := config.Load()
	if err != nil {
		return nil, MCPIndicator{},
			fmt.Errorf("load config: %w", err)
	}

	pool, err := database.NewPostgrePool(
		queryCtx,
		cfg.DatabaseURL,
	)
	if err != nil {
		return nil, MCPIndicator{},
			fmt.Errorf("connect PostgreSQL: %w", err)
	}
	defer pool.Close()

	repository := repositories.NewSQLCMarketRepository(pool)
	marketService := services.NewMarketService(repository)

	result, err := marketService.GetIndicatorDefinition(
		queryCtx,
		input.IndicatorCode,
	)
	if err != nil {
		return nil, MCPIndicator{},
			fmt.Errorf(
				"get indicator %q: %w",
				input.IndicatorCode,
				err,
			)
	}

	return nil, MCPIndicator{
		ID:             result.Indicator.ID,
		Code:           result.Indicator.Code,
		Name:           result.Indicator.Name,
		Domain:         result.Indicator.Domain,
		Description:    result.Indicator.Description,
		DefaultUnit:    result.Indicator.DefaultUnit,
		HigherIsBetter: result.Indicator.HigherIsBetter,
	}, nil
}

func NewServer() *mcp.Server {
	//Khởi tạo mcp server
	server := mcp.NewServer(
		&mcp.Implementation{
			Name:    "economic-data-demo",
			Version: "v0.1.0",
		},
		nil,
	)

	//Add tool
	mcp.AddTool(
		server,
		&mcp.Tool{ //Mô tả tool
			Name:        "get_economic_indicator",
			Description: "Get one exact economic observation.",
		},
		getEconomicIndicator, //Hàm xử lý tool
	)
	return server
}
func main() {
	//chạy MCP server qua stdio :
	//stdin : nhận JSON-RPC từ MCP Client
	//stdout : nhận JSON-RPC từ MCP Server
	if err := NewServer().Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		log.Fatal(err)
	}
}
