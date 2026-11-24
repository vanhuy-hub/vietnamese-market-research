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

	"app/internal/importers/pxweb"
	dbplatform "app/internal/platform/database"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

type options struct {
	DataDir  string
	DryRun   bool
	All      bool
	Database string
	Table    string
	Snapshot string
}

func main() {
	options := parseOptions()

	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	if options.DryRun {
		if err := runDryRun(options); err != nil {
			fmt.Fprintf(os.Stderr, "dry-run failed: %v\n", err)
			os.Exit(1)
		}

		return
	}

	if err := runImport(ctx, options); err != nil {
		fmt.Fprintf(os.Stderr, "import failed: %v\n", err)
		os.Exit(1)
	}
}

func parseOptions() options {
	var options options

	flag.StringVar(
		&options.DataDir,
		"data-dir",
		"./data/pxweb",
		"directory containing decoded PXWeb Silver datasets",
	)

	flag.BoolVar(
		&options.DryRun,
		"dry-run",
		false,
		"validate all datasets without writing database",
	)

	flag.BoolVar(
		&options.All,
		"all",
		false,
		"import every discovered PXWeb manifest",
	)

	flag.StringVar(
		&options.Database,
		"database",
		"",
		"PXWeb database name, for example Dân số và lao động",
	)

	flag.StringVar(
		&options.Table,
		"table",
		"",
		"PXWeb table code, for example V02.01.px",
	)

	flag.StringVar(
		&options.Snapshot,
		"snapshot",
		"",
		"optional source snapshot; newest snapshot is used when omitted",
	)

	flag.Parse()

	return options
}

func runDryRun(options options) error {
	report, err := pxweb.RunDryRun(options.DataDir)
	if err != nil {
		return err
	}

	fmt.Printf("tables discovered: %d\n", report.TablesDiscovered)
	fmt.Printf("valid: %d\n", report.Valid)
	fmt.Printf("invalid: %d\n", report.Invalid)
	fmt.Printf(
		"observations expected: %d\n",
		report.ObservationsExpected,
	)
	fmt.Printf("geography tables: %d\n", report.GeographyTables)
	fmt.Printf(
		"non-geography tables: %d\n",
		report.NonGeographyTables,
	)

	if report.Invalid == 0 {
		return nil
	}

	fmt.Fprintln(os.Stderr)
	fmt.Fprintln(os.Stderr, "invalid datasets:")

	for _, result := range report.Results {
		if result.Err == nil {
			continue
		}

		fmt.Fprintf(
			os.Stderr,
			"- %s: %v\n",
			result.ManifestPath,
			result.Err,
		)
	}

	return fmt.Errorf("%d datasets are invalid", report.Invalid)
}

func runImport(
	ctx context.Context,
	options options,
) error {
	if err := validateImportOptions(options); err != nil {
		return err
	}

	if err := loadDotEnv(); err != nil {
		return err
	}

	databaseURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if databaseURL == "" {
		return errors.New("DATABASE_URL is required")
	}

	pool, err := dbplatform.NewPostgrePool(ctx, databaseURL)
	if err != nil {
		return fmt.Errorf("connect PostgreSQL: %w", err)
	}
	defer pool.Close()

	if options.All {
		return runFullImport(ctx, pool, options)
	}

	return runSingleImport(ctx, pool, options)
}

func validateImportOptions(options options) error {
	if options.All {
		if strings.TrimSpace(options.Database) != "" {
			return errors.New(
				"--database cannot be combined with --all",
			)
		}

		if strings.TrimSpace(options.Table) != "" {
			return errors.New(
				"--table cannot be combined with --all",
			)
		}

		if strings.TrimSpace(options.Snapshot) != "" {
			return errors.New(
				"--snapshot cannot be combined with --all",
			)
		}

		return nil
	}

	if strings.TrimSpace(options.Database) == "" {
		return errors.New(
			"--database is required when --all is not used",
		)
	}

	if strings.TrimSpace(options.Table) == "" {
		return errors.New(
			"--table is required when --all is not used",
		)
	}

	return nil
}

func runSingleImport(
	ctx context.Context,
	pool *pgxpool.Pool,
	options options,
) error {
	result, err := pxweb.ImportOne(
		ctx,
		pool,
		pxweb.ImportOptions{
			DataDir:  options.DataDir,
			Database: options.Database,
			Table:    options.Table,
			Snapshot: options.Snapshot,
		},
	)
	if err != nil {
		return err
	}

	fmt.Printf("database: %s\n", result.Database)
	fmt.Printf("table: %s\n", result.Table)
	fmt.Printf("title: %s\n", result.Title)
	fmt.Printf("snapshot: %s\n", result.Snapshot)
	fmt.Printf("import run id: %d\n", result.ImportRunID)

	if result.Skipped {
		fmt.Println("result: skipped existing snapshot")
		return nil
	}

	fmt.Printf("result: inserted %d\n", result.InsertedRows)
	return nil
}

func runFullImport(
	ctx context.Context,
	pool *pgxpool.Pool,
	options options,
) error {
	report, importErr := pxweb.ImportAll(
		ctx,
		pool,
		options.DataDir,
	)

	fmt.Printf("tables discovered: %d\n", report.TablesDiscovered)
	fmt.Printf("imported: %d\n", report.Imported)
	fmt.Printf("skipped: %d\n", report.Skipped)
	fmt.Printf("failed: %d\n", report.Failed)
	fmt.Printf(
		"observations expected: %d\n",
		report.ObservationsExpected,
	)
	fmt.Printf(
		"observations inserted this run: %d\n",
		report.ObservationsInserted,
	)
	fmt.Printf("geography tables: %d\n", report.GeographyTables)
	fmt.Printf(
		"non-geography tables: %d\n",
		report.NonGeographyTables,
	)

	if len(report.Failures) > 0 {
		fmt.Fprintln(os.Stderr)
		fmt.Fprintln(os.Stderr, "failed datasets:")

		for _, failure := range report.Failures {
			fmt.Fprintf(
				os.Stderr,
				"- database=%q table=%q manifest=%q: %v\n",
				failure.Database,
				failure.Table,
				failure.ManifestPath,
				failure.Err,
			)
		}
	}

	if importErr != nil {
		return importErr
	}

	if report.Failed > 0 {
		return fmt.Errorf(
			"full import completed with %d failed datasets",
			report.Failed,
		)
	}

	return nil
}

func loadDotEnv() error {
	err := godotenv.Load()
	if err == nil || errors.Is(err, os.ErrNotExist) {
		return nil
	}

	return fmt.Errorf("load .env: %w", err)
}
