package main

import (
	"context"
	"errors"
	"log"
	"os"
	"os/signal"
	"strings"
	"time"

	"app/internal/mcpserver"

	"github.com/joho/godotenv"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx); err != nil && ctx.Err() == nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context) error {
	_ = godotenv.Load(".env")
	_ = godotenv.Load("../.env")
	dsn := strings.TrimSpace(os.Getenv("MCP_DATASET_DATABASE_URL"))
	if dsn == "" {
		return errors.New("MCP_DATASET_DATABASE_URL is required; use the dedicated mcp_reader role")
	}
	connectCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	pool, err := mcpserver.OpenReadPool(connectCtx, dsn)
	cancel()
	if err != nil {
		return err
	}
	defer pool.Close()
	return mcpserver.NewDatasetDemoServer(pool).Run(ctx, &mcp.StdioTransport{})
}
