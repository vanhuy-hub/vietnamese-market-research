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
	ConfigPath   string
	ValidateOnly bool
}

func main() {
	options := parseOptions()

	config, err := pxweb.LoadIndicatorMappingConfig(
		options.ConfigPath,
	)
	if err != nil {
		fmt.Fprintf(
			os.Stderr,
			"load indicator mapping failed: %v\n",
			err,
		)
		os.Exit(1)
	}

	fmt.Printf("config version: %d\n", config.Version)
	fmt.Printf("indicator definitions: %d\n", len(config.Indicators))
	fmt.Printf("dataset mappings: %d\n", len(config.Datasets))

	if options.ValidateOnly {
		fmt.Println("result: configuration is valid; database was not changed")
		return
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
		fmt.Fprintf(
			os.Stderr,
			"connect PostgreSQL failed: %v\n",
			err,
		)
		os.Exit(1)
	}
	defer pool.Close()

	report, err := pxweb.SeedIndicatorMappings(
		ctx,
		pool,
		config,
	)
	if err != nil {
		fmt.Fprintf(
			os.Stderr,
			"seed indicator mappings failed: %v\n",
			err,
		)
		os.Exit(1)
	}

	fmt.Printf(
		"indicators upserted: %d\n",
		report.IndicatorsUpserted,
	)
	fmt.Printf(
		"datasets processed: %d\n",
		report.DatasetsProcessed,
	)
	fmt.Printf(
		"mappings upserted: %d\n",
		report.MappingsUpserted,
	)
	fmt.Printf(
		"observations checked: %d\n",
		report.TotalObservations,
	)
	fmt.Printf(
		"matched exactly once: %d\n",
		report.MatchedExactlyOne,
	)

	for _, dataset := range report.DatasetReports {
		fmt.Printf(
			"- %s/%s: total=%d matched=%d unmatched=%d multiple=%d\n",
			dataset.Database,
			dataset.Table,
			dataset.TotalObservations,
			dataset.MatchedExactlyOne,
			dataset.Unmatched,
			dataset.MatchedMultiple,
		)
	}

	fmt.Println("result: indicator mappings seeded successfully")
}

func parseOptions() options {
	var options options

	flag.StringVar(
		&options.ConfigPath,
		"config",
		"./config/indicator_mappings.json",
		"path to reviewed indicator mapping configuration",
	)

	flag.BoolVar(
		&options.ValidateOnly,
		"validate-only",
		false,
		"validate configuration without accessing database",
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
