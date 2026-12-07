// seed-admin-area-crosswalks validates and stores the reviewed province
// crosswalk. It rolls the transaction back by default; --apply commits it.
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

	"app/internal/importers/geography"
	dbplatform "app/internal/platform/database"

	"github.com/joho/godotenv"
)

type options struct {
	ConfigPath string
	Apply      bool
}

func main() {
	options := parseOptions()

	config, err := geography.LoadAdminAreaCrosswalkConfig(
		options.ConfigPath,
	)
	if err != nil {
		fmt.Fprintf(
			os.Stderr,
			"load admin area crosswalk config failed: %v\n",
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

	report, err := geography.SeedAdminAreaCrosswalk(
		ctx,
		pool,
		config,
		geography.SeedAdminAreaCrosswalkOptions{
			Apply: options.Apply,
		},
	)
	if err != nil {
		fmt.Fprintf(
			os.Stderr,
			"seed admin area crosswalk failed: %v\n",
			err,
		)
		os.Exit(1)
	}

	printReport(config, report)
}

func parseOptions() options {
	var options options

	flag.StringVar(
		&options.ConfigPath,
		"config",
		"./config/admin_area_crosswalks.json",
		"path to the reviewed admin area crosswalk configuration",
	)
	flag.BoolVar(
		&options.Apply,
		"apply",
		false,
		"commit changes; without this flag the transaction is rolled back",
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
	config geography.AdminAreaCrosswalkConfig,
	report geography.AdminAreaCrosswalkSeedReport,
) {
	mode := "DRY RUN"
	if report.Applied {
		mode = "APPLIED"
	}

	fmt.Printf("mode: %s\n", mode)
	fmt.Printf("crosswalk: %s\n", config.Code)
	fmt.Printf("source boundary: %s\n", config.SourceBoundaryCode)
	fmt.Printf("target boundary: %s\n", config.TargetBoundaryCode)
	fmt.Printf("effective from: %s\n", config.EffectiveFrom)
	fmt.Printf("source provinces covered: %d\n", report.SourceAreas)
	fmt.Printf("target provinces covered: %d\n", report.TargetAreas)
	fmt.Printf("crosswalk entries: %d\n", report.Entries)
	fmt.Printf("unchanged targets: %d\n", report.UnchangedAreas)
	fmt.Printf("merged targets: %d\n", report.MergedAreas)

	if report.Applied {
		fmt.Println("result: admin area crosswalk committed")
		return
	}

	fmt.Println("result: dry-run completed; database was not changed")
	fmt.Println("run again with --apply to commit")
}
