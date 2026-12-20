// Command import-osm hợp nhất staging osm2pgsql vào schema GIS chính.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"

	"app/internal/importers/osm"
	dbplatform "app/internal/platform/database"
	"github.com/joho/godotenv"
)

func main() {
	pbf := flag.String("pbf", "./data/vietnam_osm/vietnam-261201.osm.pbf", "path to the Vietnam .osm.pbf source")
	boundary := flag.String("boundary-set", "vn_admin_2025_34", "target boundary set code")
	snapshot := flag.String("snapshot", "", "source snapshot; defaults to PBF filename")
	snapshotDate := flag.String("snapshot-date", "", "verified source observation date (YYYY-MM-DD), not import date")
	archiveOnly := flag.Bool("archive-only", false, "archive dated staging without changing current OSM or area links")
	dryRun := flag.Bool("dry-run", false, "validate PBF and staging without database writes")
	adminLevelsValue := flag.String(
		"admin-levels",
		"1,3",
		"comma-separated target admin levels; supported: 1,3",
	)
	rebuildLinks := flag.Bool(
		"rebuild-links",
		false,
		"rebuild area links from imported features without reading PBF/staging",
	)
	flag.Parse()

	adminLevels, err := parseAdminLevels(*adminLevelsValue)
	if err != nil {
		fmt.Fprintf(os.Stderr, "admin level validation failed: %v\n", err)
		os.Exit(1)
	}
	options := osm.Options{
		PBFPath: *pbf, BoundarySetCode: *boundary,
		SourceSnapshot: *snapshot, SnapshotDate:*snapshotDate, AdminLevels: adminLevels,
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
	if *archiveOnly && (*rebuildLinks || *dryRun) { fmt.Fprintln(os.Stderr,"--archive-only cannot be combined with --dry-run or --rebuild-links");os.Exit(2) }
	if *rebuildLinks {
		if *dryRun || strings.TrimSpace(*snapshotDate)!="" || strings.TrimSpace(*pbf)!="" {
			fmt.Fprintln(os.Stderr, "--rebuild-links uses the current snapshot; do not pass --dry-run, --snapshot-date, or --pbf")
			os.Exit(2)
		}
		report, err := osm.RebuildLinks(ctx, pool, *boundary, adminLevels)
		if err != nil {
			fmt.Fprintf(os.Stderr, "OSM link rebuild failed: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf(
			"rebuilt boundary=%s run=%d source_snapshot=%s active_features=%d province_links=%d ward_links=%d total_links=%d\n",
			*boundary, report.ImportRunID, report.SourceSnapshot, report.ActiveFeatures, report.ProvinceLinks,
			report.WardLinks, report.FeatureAreaLinks,
		)
		return
	}

	if *archiveOnly {
		report,err:=osm.Archive(ctx,pool,options)
		if err!=nil{fmt.Fprintf(os.Stderr,"OSM archival import failed: %v\n",err);os.Exit(1)}
		fmt.Printf("archive snapshot_id=%d observed_on=%s features=%d skipped=%t (current snapshot unchanged)\n",
			report.SnapshotID,report.ObservedOn,report.Features,report.Skipped)
		return
	}

	resolvedSnapshot, checksum, err := osm.ValidateInput(options)
	if err != nil {
		fmt.Fprintf(os.Stderr, "input validation failed: %v\n", err)
		os.Exit(1)
	}
	counts, err := osm.InspectStaging(ctx, pool)
	if err != nil {
		fmt.Fprintf(os.Stderr, "staging validation failed: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("snapshot=%s processor=%s sha256=%s staged=%d (points=%d lines=%d polygon_ways=%d polygon_relations=%d)\n",
		resolvedSnapshot, osm.ProcessorVersion, checksum, counts.Total(), counts.Points, counts.Lines,
		counts.PolygonWays, counts.PolygonRelations)
	for _, featureType := range counts.FeatureTypes() {
		fmt.Printf("  %-20s %d\n", featureType, counts.ByFeatureType[featureType])
	}
	if *dryRun {
		return
	}
	report, err := osm.Import(ctx, pool, options)
	if err != nil {
		fmt.Fprintf(os.Stderr, "OSM import failed: %v\n", err)
		os.Exit(1)
	}
	if report.ArchiveSnapshotID>0 {fmt.Printf("archive snapshot_id=%d\n",report.ArchiveSnapshotID)}
	if report.Skipped {
		fmt.Printf("skipped completed import run %d\n", report.ImportRunID)
		return
	}
	fmt.Printf(
		"completed run=%d active_features=%d province_links=%d ward_links=%d total_links=%d\n",
		report.ImportRunID, report.ActiveFeatures, report.ProvinceLinks,
		report.WardLinks, report.FeatureAreaLinks,
	)
}

func parseAdminLevels(value string) ([]int16, error) {
	parts := strings.Split(value, ",")
	levels := make([]int16, 0, len(parts))
	seen := map[int16]bool{}
	for _, part := range parts {
		parsed, err := strconv.ParseInt(strings.TrimSpace(part), 10, 16)
		if err != nil || (parsed != 1 && parsed != 3) {
			return nil, fmt.Errorf("admin levels must contain only 1 or 3")
		}
		level := int16(parsed)
		if !seen[level] {
			seen[level] = true
			levels = append(levels, level)
		}
	}
	if len(levels) == 0 {
		return nil, errors.New("at least one admin level is required")
	}
	return levels, nil
}
