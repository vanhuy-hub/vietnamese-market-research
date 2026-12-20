// Command import-danang-enterprises reads the geocoding staging JSON.
// By default it only checks candidate points against the current ward boundaries.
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

	"app/internal/importers/enterprises"
	dbplatform "app/internal/platform/database"

	"github.com/joho/godotenv"
)

func main() {
	in := flag.String("input-dir", filepath.Join("data", "danang-enterprises-staging"), "staging JSON directory")
	apply := flag.Bool("apply", false, "write enterprise and location tables")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, *in, *apply); err != nil {
		fmt.Fprintln(os.Stderr, "Import failed:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, in string, apply bool) error {
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return errors.New("cannot load backend .env")
	}
	dsn := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if dsn == "" {
		return errors.New("DATABASE_URL missing; run from backend")
	}
	pool, err := dbplatform.NewPostgrePool(ctx, dsn)
	if err != nil {
		return errors.New("cannot connect to PostgreSQL; check DATABASE_URL")
	}
	defer pool.Close()
	return enterprises.Run(ctx, pool, in, apply, os.Stdout)
}
