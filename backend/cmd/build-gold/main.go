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
	goldtransform "app/internal/transformers/gold"

	"github.com/joho/godotenv"
)

type options struct {
	SourceCode string
	Database   string
	Table      string
}

func main() {
	options := parseOptions()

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

	report, err := goldtransform.TransformDataset(
		ctx,
		pool,
		goldtransform.TransformDatasetOptions{
			SourceCode: options.SourceCode,
			Database:   options.Database,
			Table:      options.Table,
		},
	)
	if err != nil {
		fmt.Fprintf(os.Stderr, "build Gold failed: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("dataset id: %d\n", report.DatasetID)
	fmt.Printf("database: %s\n", report.Database)
	fmt.Printf("table: %s\n", report.Table)
	fmt.Printf(
		"Silver observations: %d\n",
		report.TotalObservations,
	)
	fmt.Printf(
		"matched exactly one mapping: %d\n",
		report.MatchedExactlyOne,
	)
	fmt.Printf("unmatched: %d\n", report.Unmatched)
	fmt.Printf(
		"matched multiple mappings: %d\n",
		report.MatchedMultiple,
	)
	fmt.Printf("Gold rows upserted: %d\n", report.UpsertedRows)
	fmt.Printf(
		"resolved geography: %d\n",
		report.ResolvedGeography,
	)
	fmt.Printf(
		"unresolved geography: %d\n",
		report.UnresolvedGeography,
	)
	fmt.Printf(
		"not applicable geography: %d\n",
		report.NotApplicable,
	)

	fmt.Println("result: Gold transformation completed")
}

func parseOptions() options {
	var options options

	flag.StringVar(
		&options.SourceCode,
		"source",
		"nso_pxweb",
		"catalog source code",
	)

	flag.StringVar(
		&options.Database,
		"database",
		"Dân số và lao động",
		"source database name",
	)

	flag.StringVar(
		&options.Table,
		"table",
		"V02.01.px",
		"source table code",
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
