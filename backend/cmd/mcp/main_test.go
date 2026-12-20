package main

import (
	"app/internal/mcpserver"
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestCatalogContainsMarketTools(t *testing.T) {
	ctx := context.Background()
	// pgxpool.New is lazy: publishing a catalog does not use a database.
	pool, err := pgxpool.New(ctx, "postgres://unused:unused@127.0.0.1:1/unused")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	server, err := mcpserver.NewServer(pool, "")
	if err != nil {
		t.Fatal(err)
	}
	st, ct := mcp.NewInMemoryTransports()
	ss, err := server.Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ss.Close()
	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "0.1.0"}, nil)
	cs, err := client.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	names := map[string]bool{}
	for tool, err := range cs.Tools(ctx, nil) {
		if err != nil {
			t.Fatal(err)
		}
		if tool.Annotations == nil || !tool.Annotations.ReadOnlyHint {
			t.Fatalf("tool is not marked read-only: %s", tool.Name)
		}
		if names[tool.Name] {
			t.Fatalf("duplicate tool %s", tool.Name)
		}
		names[tool.Name] = true
	}
	for _, name := range []string{"get_economic_indicator", "resolve_admin_area", "get_area_indicators", "list_indicator_years", "search_data_catalog", "query_indicators", "search_legal_evidence", "get_legal_document_section", "list_osm_snapshots", "list_nearby_osm", "screen_areas"} {
		if !names[name] {
			t.Errorf("missing tool %s", name)
		}
	}
}
