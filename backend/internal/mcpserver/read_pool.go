package mcpserver

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgxpool"
)

// OpenReadPool uses read-only transaction defaults even in development.
// Use MCP_DATABASE_URL with a SELECT-only role in production as well.
func OpenReadPool(ctx context.Context, dsn string) (*pgxpool.Pool,error) {
	config,err:=pgxpool.ParseConfig(dsn)
	if err!=nil { return nil,errors.New("invalid MCP database connection configuration") }
	config.ConnConfig.RuntimeParams["default_transaction_read_only"]="on"
	if config.MaxConns>4 { config.MaxConns=4 }
	if config.MinConns>config.MaxConns { config.MinConns=config.MaxConns }
	pool,err:=pgxpool.NewWithConfig(ctx,config)
	if err!=nil { return nil,errors.New("cannot create MCP read-only database pool") }
	if err=pool.Ping(ctx);err!=nil {
		pool.Close()
		return nil,errors.New("cannot connect to MCP read-only database")
	}
	return pool,nil
}
