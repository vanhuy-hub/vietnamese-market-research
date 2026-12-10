package main

import (
	"context"
	"encoding/json"
	"log"
	"testing"

	"github.com/joho/godotenv"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestMCPCallTool(t *testing.T) {

	if err := godotenv.Load("../../.env"); err != nil {
		t.Fatal(err)
	}

	//Tạo 2 đầu của 1 đường truyền trong bộ nhớ RAM : clientSession -> clientTransport <=> serverTransport <- serverSession
	serverTransport, clientTransport := mcp.NewInMemoryTransports()

	//Tạo server session có transport là serverTransport
	serverSession, err := NewServer().Connect(
		context.Background(),
		serverTransport,
		nil,
	)

	if err != nil {
		t.Fatalf("connect MCP server:%v", err)
	}

	//Đóng kết nối  server session khi end test
	t.Cleanup(func() {
		_ = serverSession.Close()
	})

	client := mcp.NewClient(
		&mcp.Implementation{
			Name:    "test-client",
			Version: "v0.1.0",
		}, nil,
	)

	//Kết nối client
	clientSession, err := client.Connect(
		context.Background(),
		clientTransport,
		nil,
	)

	if err != nil {
		t.Fatalf("init MCP client:%v", err)
	}
	//Đóng kết nối  client session khi end test
	t.Cleanup(func() {
		_ = clientSession.Close()
	})
	result, err := clientSession.CallTool(
		context.Background(),
		&mcp.CallToolParams{
			Name: "get_economic_indicator",
			Arguments: map[string]any{
				"indicator_code": "trained_labor_rate",
			},
		},
	)

	if err != nil {
		t.Fatalf("CallTool protocol error: %v", err)
	}

	if result == nil {
		t.Fatal("CallTool returned nil result without error")
	}

	data, err := json.Marshal(result.StructuredContent)
	if err != nil {
		log.Fatal(err)
	}

	var output MCPIndicator

	if err := json.Unmarshal(data, &output); err != nil {
		log.Fatal(err)
	}

	if output.Code != "trained_labor_rate" {
		t.Fatalf("code doesn't match:")
	}

}
