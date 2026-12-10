// build-market-scores calculates versioned derived metrics and decision-support
// scores for one boundary set. It rolls back by default and commits only with
// --apply.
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
	"app/internal/transformers/marketscore"

	"github.com/joho/godotenv"
)

type options struct {
	ConfigPath      string
	BoundarySetCode string
	FromYear        int
	ToYear          int
	Apply           bool
}

func main() {
	options := parseOptions()
	if err := validateOptions(options); err != nil {
		fmt.Fprintf(os.Stderr, "invalid options: %v\n", err)
		os.Exit(1)
	}

	config, err := marketscore.LoadConfig(options.ConfigPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "load derived indicator config failed: %v\n", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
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

	report, err := marketscore.Build(ctx, pool, config, marketscore.BuildOptions{
		BoundarySetCode: options.BoundarySetCode,
		FromYear:        int16(options.FromYear),
		ToYear:          int16(options.ToYear),
		Apply:           options.Apply,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "build derived market indicators failed: %v\n", err)
		os.Exit(1)
	}

	mode := "DRY RUN"
	if report.Applied {
		mode = "APPLIED"
	}
	fmt.Printf("mode: %s\n", mode)
	fmt.Printf("boundary set: %s\n", options.BoundarySetCode)
	fmt.Printf("year range: %d-%d\n", options.FromYear, options.ToYear)
	fmt.Printf("derived definitions seeded: %d\n", report.DefinitionsSeeded)
	fmt.Printf("complete values: %d\n", report.CompleteValues)
	fmt.Printf("insufficient values: %d\n", report.InsufficientValues)
	fmt.Printf("lineage inputs: %d\n", report.LineageInputs)
	if !report.Applied {
		fmt.Println("result: dry-run completed; run again with --apply to commit")
		return
	}
	fmt.Println("result: derived market indicators committed")
}

func parseOptions() options {
	var options options
	flag.StringVar(&options.ConfigPath, "config", "./config/market_scores.json", "path to reviewed derived indicator definitions")
	flag.StringVar(&options.BoundarySetCode, "boundary", "vn_admin_pre_2025_63", "boundary set code to score")
	flag.IntVar(&options.FromYear, "from-year", 0, "first year to rebuild")
	flag.IntVar(&options.ToYear, "to-year", 0, "last year to rebuild")
	flag.BoolVar(&options.Apply, "apply", false, "commit changes; otherwise roll back")
	flag.Parse()
	return options
}

func validateOptions(options options) error {
	if strings.TrimSpace(options.BoundarySetCode) == "" {
		return errors.New("boundary is required")
	}
	if options.FromYear < 1800 || options.FromYear > 2200 {
		return errors.New("from-year must be between 1800 and 2200")
	}
	if options.ToYear < 1800 || options.ToYear > 2200 {
		return errors.New("to-year must be between 1800 and 2200")
	}
	if options.FromYear > options.ToYear {
		return errors.New("from-year must not be greater than to-year")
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
