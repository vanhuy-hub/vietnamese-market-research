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

	"github.com/joho/godotenv"
)

type options struct {
	ConfigPath string
	Apply      bool
}

func main() {
	options := parseOptions()

	config, err := pxweb.LoadGeographyMappingConfig(
		options.ConfigPath,
	)
	if err != nil {
		fmt.Fprintf(
			os.Stderr,
			"load geography mapping config failed: %v\n",
			err,
		)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	if err := loadDotEnv(); err != nil {
		fmt.Fprintf(
			os.Stderr,
			"load environment failed: %v\n",
			err,
		)
		os.Exit(1)
	}

	databaseURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if databaseURL == "" {
		fmt.Fprintln(os.Stderr, "DATABASE_URL is required")
		os.Exit(1)
	}

	pool, err := dbplatform.NewPostgrePool(ctx, databaseURL)
	if err != nil {
		fmt.Fprintf(
			os.Stderr,
			"connect PostgreSQL failed: %v\n",
			err,
		)
		os.Exit(1)
	}
	defer pool.Close()

	report, resolveErr := pxweb.ResolveSilverGeographies(
		ctx,
		pool,
		config.SourceCode,
		config.BoundaryCode,
		pxweb.ResolveSilverGeographiesOptions{
			Apply: options.Apply,
		},
	)

	printReport(config, report)

	if resolveErr != nil {
		fmt.Fprintf(
			os.Stderr,
			"resolve Silver geographies failed: %v\n",
			resolveErr,
		)
		os.Exit(1)
	}
}

func parseOptions() options {
	var options options

	flag.StringVar(
		&options.ConfigPath,
		"config",
		"./config/geography_mappings.json",
		"path to reviewed geography mapping configuration",
	)

	flag.BoolVar(
		&options.Apply,
		"apply",
		false,
		"commit Silver geography updates; default is dry-run",
	)

	flag.Parse()

	return options
}

func loadDotEnv() error {
	err := godotenv.Load()
	if err == nil || errors.Is(err, os.ErrNotExist) {
		return nil
	}

	return fmt.Errorf("load .env: %w", err)
}

func printReport(
	config pxweb.GeographyMappingConfig,
	report pxweb.GeographyResolutionReport,
) {
	mode := "DRY RUN"
	if report.Applied {
		mode = "APPLIED"
	}

	fmt.Printf("mode: %s\n", mode)
	fmt.Printf("source: %s\n", config.SourceCode)
	fmt.Printf("boundary: %s\n", config.BoundaryCode)
	fmt.Printf("can apply: %t\n", report.CanApply)

	fmt.Printf(
		"unclassified datasets: %d\n",
		report.UnclassifiedDatasets,
	)

	fmt.Println()
	fmt.Println("all target Silver observations:")
	fmt.Printf("  total: %d\n", report.TargetObservations)
	fmt.Printf("  resolved: %d\n", report.ResolvedObservations)
	fmt.Printf("  not applicable: %d\n", report.NotApplicable)
	fmt.Printf(
		"  unresolved: %d\n",
		report.UnresolvedObservations,
	)
	fmt.Printf("  unmapped: %d\n", report.UnmappedObservations)
	fmt.Printf(
		"  ambiguous: %d\n",
		report.AmbiguousObservations,
	)

	fmt.Println()
	fmt.Println("Gold-eligible Silver observations:")
	fmt.Printf(
		"  total: %d\n",
		report.GoldEligibleObservations,
	)
	fmt.Printf(
		"  resolved: %d\n",
		report.GoldEligibleResolved,
	)
	fmt.Printf(
		"  not applicable: %d\n",
		report.GoldEligibleNotApplicable,
	)
	fmt.Printf(
		"  unresolved: %d\n",
		report.GoldEligibleUnresolved,
	)
	fmt.Printf(
		"  unmapped: %d\n",
		report.GoldEligibleUnmapped,
	)
	fmt.Printf(
		"  ambiguous: %d\n",
		report.GoldEligibleAmbiguous,
	)

	fmt.Println()
	fmt.Printf(
		"Silver rows needing update: %d\n",
		report.RowsNeedingUpdate,
	)
	fmt.Printf(
		"Silver rows updated in transaction: %d\n",
		report.RowsUpdated,
	)

	if report.Applied {
		fmt.Println("result: Silver geography resolution committed")
		return
	}

	if report.CanApply {
		fmt.Println(
			"result: dry-run succeeded; database was rolled back",
		)
		fmt.Println("run again with --apply to commit")
		return
	}

	fmt.Println(
		"result: dry-run found blockers; database was not changed",
	)
}
