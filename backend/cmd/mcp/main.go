package main

import (
	"context"
	"errors"
	"log"
	"os"
	"os/signal"
	"strconv"
	"strings"

	"app/internal/mcpserver"
	"app/internal/repositories"
	"app/internal/services"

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
	// Environment wins; files are only defaults. Never log the DSN.
	_ = godotenv.Load(".env")
	_ = godotenv.Load("../.env")
	dsn := strings.TrimSpace(os.Getenv("DATABASE_URL"))

	if dsn == "" {
		return errors.New("DATABASE_URL is missing (use a PostgreSQL address reachable from Windows)")
	}
	pool, err := mcpserver.OpenReadPool(ctx, dsn)
	if err != nil {
		return errors.New("cannot connect to PostgreSQL; check DATABASE_URL, host port and database credentials")
	}
	defer pool.Close()
	key := strings.TrimSpace(os.Getenv("GOOGLE_API_KEY"))
	if key == "" {
		key = strings.TrimSpace(os.Getenv("GEMINI_API_KEY"))
	}
	placeDailyLimit, _ := strconv.Atoi(strings.TrimSpace(os.Getenv("VIETMAP_MAP_SEARCH_PLACE_DAILY_LIMIT")))
	mapSearchService := services.NewMapSearchService(
		repositories.NewSQLCMapSearchRepository(pool),
		strings.TrimSpace(os.Getenv("VIETMAP_API_KEY")), placeDailyLimit,
	)
	server, err := mcpserver.NewServer(pool, key, mapSearchService)
	if err != nil {
		return err
	}
	if datasetDSN := strings.TrimSpace(os.Getenv("MCP_DATASET_DATABASE_URL")); datasetDSN != "" {
		datasetPool, err := mcpserver.OpenDatasetPool(ctx, datasetDSN)
		if err != nil {
			return err
		}
		defer datasetPool.Close()
		mcpserver.RegisterDatasetTools(server, datasetPool)
	}
	// stdout belongs exclusively to MCP JSON-RPC. CLI output is on the client.
	return server.Run(ctx, &mcp.StdioTransport{})
}
