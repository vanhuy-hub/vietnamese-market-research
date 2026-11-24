package database

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func NewPostgrePool(
	ctx context.Context,
	databaseURL string,
) (*pgxpool.Pool, error) {
	//Tạo config với database url
	poolConfig, err := pgxpool.ParseConfig(databaseURL)

	if err != nil {
		return nil, fmt.Errorf("parse database config: %w", err)
	}

	//Tạo pool connection với config và ctx (time out)
	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)

	if err != nil {
		return nil, fmt.Errorf("create database pool: %w", err)
	}

	//Tạo context timeout cho ping connection test
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)

	defer cancel()

	if err := pool.Ping(pingCtx); err != nil {
		//Nếu ping 1 connection từ pool thất bại phải Close pool trước khi return
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}

	return pool, nil

}
