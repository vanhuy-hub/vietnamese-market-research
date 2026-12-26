package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os/exec"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func main() {
	indicator := flag.String("indicator", "", "Mã đã tìm thấy trong catalog")
	year := flag.Int("year", 2025, "Năm quan sát")
	flag.Parse()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// 1. Mở phiên MCP qua stdin/stdout của server.
	client := mcp.NewClient(&mcp.Implementation{
		Name: "query-demo", Version: "1.0.0",
	}, nil)
	session, err := client.Connect(ctx, &mcp.CommandTransport{
		Command: exec.CommandContext(ctx, `.\market-mcp.exe`),
	}, nil)
	if err != nil {
		log.Fatal(err)
	}
	defer session.Close()

	// 2. Chưa biết mã thì tra catalog. Có mã rồi thì tra số liệu.
	name := "search_data_catalog"
	args := map[string]any{
		"query":         "diện tích",
		"areas":         []string{"Đà Nẵng"},
		"boundary_code": "vn_admin_2025_34",
		"limit":         5,
	}
	if *indicator != "" {
		name = "query_indicators"
		args = map[string]any{
			"operation":     "lookup",
			"indicators":    []string{*indicator},
			"areas":         []string{"Đà Nẵng"},
			"boundary_code": "vn_admin_2025_34",
			"year":          *year,
		}
	}

	// 3. Gửi tools/call và in JSON gốc, không nhờ LLM diễn giải.
	result, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: name, Arguments: args,
	})
	if err != nil {
		log.Fatal(err)
	}
	if result.IsError {
		log.Fatalf("Tool %s báo lỗi: %v", name, result.Content)
	}
	data, err := json.MarshalIndent(result.StructuredContent, "", "  ")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(string(data))
}
