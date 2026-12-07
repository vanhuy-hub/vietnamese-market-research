// Command import-osm hợp nhất staging osm2pgsql vào schema GIS chính.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"app/internal/importers/osm"
	dbplatform "app/internal/platform/database"
	"github.com/joho/godotenv"
)

func main() {
	pbf := flag.String("pbf", "", "path to the Vietnam .osm.pbf source")
	boundary := flag.String("boundary-set", "vn_admin_2025_34", "target boundary set code")
	snapshot := flag.String("snapshot", "", "source snapshot; defaults to PBF filename")
	dryRun := flag.Bool("dry-run", false, "validate PBF and staging without database writes")
	flag.Parse()

	options := osm.Options{PBFPath: *pbf, BoundarySetCode: *boundary, SourceSnapshot: *snapshot}
	resolvedSnapshot, checksum, err := osm.ValidateInput(options)
	if err != nil {
		fmt.Fprintf(os.Stderr, "input validation failed: %v\n", err)
		os.Exit(1)
	}
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		fmt.Fprintf(os.Stderr, "load .env: %v\n", err)
		os.Exit(1)
	}
	databaseURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if databaseURL == "" {
		fmt.Fprintln(os.Stderr, "DATABASE_URL is required")
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	pool, err := dbplatform.NewPostgrePool(ctx, databaseURL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "connect PostgreSQL: %v\n", err)
		os.Exit(1)
	}
	defer pool.Close()
	counts, err := osm.InspectStaging(ctx, pool)
	if err != nil {
		fmt.Fprintf(os.Stderr, "staging validation failed: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("snapshot=%s sha256=%s staged=%d (points=%d lines=%d polygon_ways=%d polygon_relations=%d)\n",
		resolvedSnapshot, checksum, counts.Total(), counts.Points, counts.Lines,
		counts.PolygonWays, counts.PolygonRelations)
	if *dryRun {
		return
	}
	report, err := osm.Import(ctx, pool, options)
	if err != nil {
		fmt.Fprintf(os.Stderr, "OSM import failed: %v\n", err)
		os.Exit(1)
	}
	if report.Skipped {
		fmt.Printf("skipped completed import run %d\n", report.ImportRunID)
		return
	}
	fmt.Printf("completed run=%d active_features=%d province_links=%d\n",
		report.ImportRunID, report.ActiveFeatures, report.FeatureAreaLinks)
}
