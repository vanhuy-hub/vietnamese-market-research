// Command import-danang-enterprises reads catalog-specific geocoding staging JSON.
// By default it checks identity and candidate points without writing to the database.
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
	source := flag.String("source", "supporting", "enterprise catalog alias in config/enterprise_catalogs.json")
	in := flag.String("input-dir", "", "staging JSON directory (defaults depend on catalog)")
	config := flag.String("catalog-file", "", "catalog registry path (default config/enterprise_catalogs.json)")
	apply := flag.Bool("apply", false, "write enterprise, source membership and location tables")
	includeCandidates := flag.Bool("include-candidates", false, "MVP: include nonempty candidate records; fallback points are unverified")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, *in, *source, *config, *apply, *includeCandidates); err != nil {
		fmt.Fprintln(os.Stderr, "Import failed:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, in, source, config string, apply, includeCandidates bool) error {
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return errors.New("cannot load backend .env")
	}
	if config == "" {
		config = strings.TrimSpace(os.Getenv("ENTERPRISE_CATALOG_CONFIG"))
	}
	if config == "" {
		config = filepath.Join("config", "enterprise_catalogs.json")
	}
	catalogs, err := enterprises.LoadCatalogRegistry(config)
	if err != nil {
		return err
	}
	catalog, exists := catalogs[source]
	if !exists {
		return fmt.Errorf("unknown enterprise catalog alias %q", source)
	}
	if in == "" {
		in = catalog.DefaultInputDir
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
	return enterprises.Run(ctx, pool, in, catalog, apply, includeCandidates, os.Stdout)
}
