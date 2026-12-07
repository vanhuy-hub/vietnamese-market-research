// - Là entry point chạy từ terminal.
// - Đọc .env và DATABASE_URL.
// - Mặc định rollback.
// - Chỉ commit khi có --apply.
// - In báo cáo mapping và coverage.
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

	report, err := pxweb.SeedGeographyMappings(
		ctx,
		pool,
		config,
		pxweb.SeedGeographyMappingsOptions{
			Apply: options.Apply,
		},
	)
	if err != nil {
		fmt.Fprintf(
			os.Stderr,
			"seed geography mappings failed: %v\n",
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
		"./config/geography_mappings.json",
		"path to reviewed geography mapping configuration",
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
	config pxweb.GeographyMappingConfig,
	report pxweb.GeographyMappingSeedReport,
) {
	mode := "DRY RUN"
	if report.Applied {
		mode = "APPLIED"
	}

	fmt.Printf("mode: %s\n", mode)
	fmt.Printf("source: %s\n", config.SourceCode)
	fmt.Printf("boundary: %s\n", config.BoundaryCode)
	fmt.Printf(
		"datasets updated: %d\n",
		report.DatasetsUpdated,
	)

	fmt.Println()
	fmt.Println("mapping writes:")
	fmt.Printf(
		"  automatic: %d\n",
		report.AutomaticMappingsUpserted,
	)
	fmt.Printf(
		"  aliases: %d\n",
		report.AliasMappingsUpserted,
	)
	fmt.Printf(
		"  not applicable: %d\n",
		report.NotApplicableUpserted,
	)
	fmt.Printf(
		"  unresolved: %d\n",
		report.UnresolvedUpserted,
	)

	fmt.Println()
	fmt.Println("mapping catalog:")
	fmt.Printf(
		"  resolved: %d\n",
		report.ResolvedMappings,
	)
	fmt.Printf(
		"  not applicable: %d\n",
		report.NotApplicableMappings,
	)
	fmt.Printf(
		"  unresolved: %d\n",
		report.UnresolvedMappings,
	)

	fmt.Println()
	fmt.Println("all Silver geography observations:")
	fmt.Printf(
		"  total: %d\n",
		report.SilverGeoObservations,
	)
	fmt.Printf(
		"  resolved: %d\n",
		report.SilverResolved,
	)
	fmt.Printf(
		"  not applicable: %d\n",
		report.SilverNotApplicable,
	)
	fmt.Printf(
		"  unresolved: %d\n",
		report.SilverUnresolved,
	)
	fmt.Printf(
		"  unmapped: %d\n",
		report.SilverUnmapped,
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

	if report.Applied {
		fmt.Println()
		fmt.Println("result: geography mappings committed")
		return
	}

	fmt.Println()
	fmt.Println("result: dry-run completed; database was not changed")
	fmt.Println("run again with --apply to commit")
}
