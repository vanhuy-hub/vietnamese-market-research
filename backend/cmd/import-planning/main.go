package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"

	"app/internal/importers/planning"
	dbplatform "app/internal/platform/database"

	"github.com/joho/godotenv"
)

func main() {
	input := flag.String("input-dir",
		filepath.Join("data", "danang-planning-staging"), "staging directory")
	apply := flag.Bool("apply", false, "insert into PostgreSQL")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, *input, *apply); err != nil {
		fmt.Fprintln(os.Stderr, "Import failed:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, input string, apply bool) error {
	// Dry-run chỉ kiểm tra file, chưa cần PostgreSQL.
	if !apply {
		return planning.Run(ctx, nil, input, false, os.Stdout)
	}
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return errors.New("cannot load backend .env")
	}
	dsn := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if dsn == "" {
		return errors.New("DATABASE_URL missing")
	}

	pool, err := dbplatform.NewPostgrePool(ctx, dsn)
	if err != nil {
		return errors.New("cannot connect to PostgreSQL")
	}
	defer pool.Close()
	return planning.Run(ctx, pool, input, true, os.Stdout)
}
