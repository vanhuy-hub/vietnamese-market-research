# MCP dataset query demo

This is a separate, read-only MCP server for learning. It is not registered
in the web chatbot or the standard cmd/mcp server.

1. `describe_query_schema` exposes a curated semantic schema: dataset, grain,
   provenance, dimensions, metrics, filters and limits. It does not enumerate
   PostgreSQL system tables or accept a schema name from Gemini.
2. Gemini calls `query_dataset` with structured arguments.
3. Go validates fields and bounds, and sends one bound JSON parameter to the
   fixed query in `db/queries/mcp_dataset.sql`. All source tables and joins are
   defined there; the model cannot choose a raw SQL expression.
4. The MCP result wraps the rows under `structuredContent.data`. Inspect the
   trace and raw evidence separately from Gemini's phrasing.

## PowerShell (from backend)

```powershell
sqlc generate
go test ./internal/mcpserver -run TestNormalizeDatasetQuery
go build -o .\market-mcp-dataset-demo.exe ./cmd/mcp-dataset-demo
go run ./cmd/mcp-ask -server .\market-mcp-dataset-demo.exe -list-tools
go run ./cmd/mcp-ask -server .\market-mcp-dataset-demo.exe -trace -evidence -q "Trong danh mục công nghiệp hỗ trợ Đà Nẵng, đếm doanh nghiệp cơ khí theo xã phường và nhóm ngành. Lấy tối đa 5 nhóm có nhiều hồ sơ nhất."
```

Use your local dev database with the enterprise migration and data in place.
`MCP_DATABASE_URL` is preferred over `DATABASE_URL`; it must be reachable
from Windows. Existing `mcp-ask` model and API-key settings apply to the last
command. The binary itself does not call Gemini. No new migration is needed.

## Inspect without Gemini

Open the demo executable as a local STDIO MCP server using an MCP client. Run
`describe_query_schema` with `{}`, then `query_dataset` with:

```json
{
  "dataset": "danang_supporting_industries",
  "metrics": ["enterprise_count", "mapped_count"],
  "group_by": ["ward", "industry_group"],
  "filters": {"industry": "cơ khí"},
  "order_by": "enterprise_count",
  "limit": 5
}
```

A null ward means no suitable mapped office location, not zero enterprises.
Mapped includes unverified points. Counts are directory records, not official
citywide totals or a time series. `matched_count` is before the top-N group
limit; `truncated` indicates that some groups were omitted.
