// Command backfill-admin-area-areas materializes area_km2 for GIS areas.
//
// Precedence:
//  1. A positive numeric source_properties.areaKm2 value.
//  2. Geodesic area calculated by ST_Area(geom::geography).
//
// The command is a dry run by default. Pass --apply to commit.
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

	dbplatform "app/internal/platform/database"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

type options struct {
	BoundaryCode string
	Apply        bool
	Force        bool
}

type backfillReport struct {
	Applied            bool
	Updated            int64
	FromSourceMetadata int64
	FromPostGIS        int64
	Coverage           []coverageRow
}

type coverageRow struct {
	BoundaryCode string
	Total        int64
	WithArea     int64
	MissingArea  int64
}

func main() {
	opts := parseOptions()

	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	if err := loadDotEnv(); err != nil {
		fmt.Fprintf(os.Stderr, "load environment failed: %v\n", err)
		os.Exit(1)
	}

	databaseURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if databaseURL == "" {
		fmt.Fprintln(os.Stderr, "DATABASE_URL is required")
		os.Exit(1)
	}

	pool, err := dbplatform.NewPostgrePool(ctx, databaseURL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "connect PostgreSQL failed: %v\n", err)
		os.Exit(1)
	}
	defer pool.Close()

	report, err := backfillAreas(ctx, pool, opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "backfill admin area measurements failed: %v\n", err)
		os.Exit(1)
	}

	printReport(report)
}

func parseOptions() options {
	var opts options

	flag.StringVar(
		&opts.BoundaryCode,
		"boundary-code",
		"",
		"only process one boundary set; empty means all boundary sets",
	)

	flag.BoolVar(
		&opts.Apply,
		"apply",
		false,
		"commit changes; without this flag the transaction is rolled back",
	)

	flag.BoolVar(
		&opts.Force,
		"force",
		false,
		"recalculate rows that already contain area_km2",
	)

	flag.Parse()
	opts.BoundaryCode = strings.TrimSpace(opts.BoundaryCode)

	return opts
}

func loadDotEnv() error {
	err := godotenv.Load()
	if err == nil || errors.Is(err, os.ErrNotExist) {
		return nil
	}

	return fmt.Errorf("load .env: %w", err)
}

func backfillAreas(
	ctx context.Context,
	pool *pgxpool.Pool,
	opts options,
) (backfillReport, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return backfillReport{}, fmt.Errorf("begin transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback(context.Background())
	}()

	if _, err := tx.Exec(ctx, "SET LOCAL lock_timeout = '5s'"); err != nil {
		return backfillReport{}, fmt.Errorf("set lock timeout: %w", err)
	}
	if _, err := tx.Exec(ctx, "SET LOCAL statement_timeout = '120s'"); err != nil {
		return backfillReport{}, fmt.Errorf("set statement timeout: %w", err)
	}

	if err := validateBoundaryCode(ctx, tx, opts.BoundaryCode); err != nil {
		return backfillReport{}, err
	}

	report := backfillReport{Applied: opts.Apply}

	const updateQuery = `
		WITH candidates AS (
			SELECT
				area.id,
				CASE
					WHEN btrim(
						COALESCE(
							area.source_properties->>'areaKm2',
							''
						)
					) ~ '^[0-9]+([.][0-9]+)?$'
					AND (
						area.source_properties->>'areaKm2'
					)::numeric > 0
						THEN ROUND(
							(
								area.source_properties->>'areaKm2'
							)::numeric,
							2
						)
					ELSE ROUND(
						(
							ST_Area(area.geom::geography)
							/ 1000000.0
						)::numeric,
						2
					)
				END AS calculated_area_km2,
				CASE
					WHEN btrim(
						COALESCE(
							area.source_properties->>'areaKm2',
							''
						)
					) ~ '^[0-9]+([.][0-9]+)?$'
					AND (
						area.source_properties->>'areaKm2'
					)::numeric > 0
						THEN 'source_metadata'
					ELSE 'postgis_geography'
				END AS calculated_area_method
			FROM gis.admin_areas AS area
			JOIN gis.boundary_sets AS boundary_set
				ON boundary_set.id = area.boundary_set_id
			WHERE (
				$1::text = ''
				OR boundary_set.code = $1::text
			)
			AND area.geom IS NOT NULL
			AND (
				$2::boolean = true
				OR area.area_km2 IS NULL
			)
		),
		updated AS (
			UPDATE gis.admin_areas AS area
			SET
				area_km2 = candidate.calculated_area_km2,
				area_method = candidate.calculated_area_method,
				updated_at = now()
			FROM candidates AS candidate
			WHERE candidate.id = area.id
			  AND candidate.calculated_area_km2 > 0
			RETURNING area.area_method
		)
		SELECT
			COUNT(*)::bigint AS updated_count,
			COUNT(*) FILTER (
				WHERE area_method = 'source_metadata'
			)::bigint AS source_metadata_count,
			COUNT(*) FILTER (
				WHERE area_method = 'postgis_geography'
			)::bigint AS postgis_count
		FROM updated
	`

	err = tx.QueryRow(
		ctx,
		updateQuery,
		opts.BoundaryCode,
		opts.Force,
	).Scan(
		&report.Updated,
		&report.FromSourceMetadata,
		&report.FromPostGIS,
	)
	if err != nil {
		return backfillReport{}, fmt.Errorf("update area measurements: %w", err)
	}

	coverage, err := queryCoverage(ctx, tx, opts.BoundaryCode)
	if err != nil {
		return backfillReport{}, err
	}
	report.Coverage = coverage

	if opts.Apply {
		if err := tx.Commit(ctx); err != nil {
			return backfillReport{}, fmt.Errorf("commit transaction: %w", err)
		}
		return report, nil
	}

	if err := tx.Rollback(ctx); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
		return backfillReport{}, fmt.Errorf("rollback dry run: %w", err)
	}

	return report, nil
}

func validateBoundaryCode(
	ctx context.Context,
	tx pgx.Tx,
	boundaryCode string,
) error {
	if boundaryCode == "" {
		return nil
	}

	var exists bool
	err := tx.QueryRow(
		ctx,
		`SELECT EXISTS (
			SELECT 1
			FROM gis.boundary_sets
			WHERE code = $1
		)`,
		boundaryCode,
	).Scan(&exists)
	if err != nil {
		return fmt.Errorf("validate boundary code: %w", err)
	}
	if !exists {
		return fmt.Errorf("boundary set %q does not exist", boundaryCode)
	}

	return nil
}

func queryCoverage(
	ctx context.Context,
	tx pgx.Tx,
	boundaryCode string,
) ([]coverageRow, error) {
	const query = `
		SELECT
			boundary_set.code,
			COUNT(area.id)::bigint AS total,
			COUNT(area.area_km2)::bigint AS with_area,
			COUNT(area.id) FILTER (
				WHERE area.area_km2 IS NULL
			)::bigint AS missing_area
		FROM gis.boundary_sets AS boundary_set
		LEFT JOIN gis.admin_areas AS area
			ON area.boundary_set_id = boundary_set.id
		WHERE (
			$1::text = ''
			OR boundary_set.code = $1::text
		)
		GROUP BY boundary_set.id, boundary_set.code
		ORDER BY boundary_set.id
	`

	rows, err := tx.Query(ctx, query, boundaryCode)
	if err != nil {
		return nil, fmt.Errorf("query area coverage: %w", err)
	}
	defer rows.Close()

	coverage := make([]coverageRow, 0)
	for rows.Next() {
		var item coverageRow
		if err := rows.Scan(
			&item.BoundaryCode,
			&item.Total,
			&item.WithArea,
			&item.MissingArea,
		); err != nil {
			return nil, fmt.Errorf("scan area coverage: %w", err)
		}
		coverage = append(coverage, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate area coverage: %w", err)
	}

	return coverage, nil
}

func printReport(report backfillReport) {
	mode := "DRY RUN"
	if report.Applied {
		mode = "APPLIED"
	}

	fmt.Printf("mode: %s\n", mode)
	fmt.Printf("rows updated: %d\n", report.Updated)
	fmt.Printf("from source metadata: %d\n", report.FromSourceMetadata)
	fmt.Printf("from PostGIS geography: %d\n", report.FromPostGIS)
	fmt.Println("coverage:")

	for _, item := range report.Coverage {
		fmt.Printf(
			"  %s: total=%d with_area=%d missing=%d\n",
			item.BoundaryCode,
			item.Total,
			item.WithArea,
			item.MissingArea,
		)
	}
}
