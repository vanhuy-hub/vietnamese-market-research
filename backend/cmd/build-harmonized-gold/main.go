// build-harmonized-gold computes reviewed historical indicators for a target
// administrative boundary. It rolls back by default and commits with --apply.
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
	"app/internal/transformers/harmonized"

	"github.com/joho/godotenv"
)

type options struct {
	ConfigPath    string
	CrosswalkCode string
	FromYear      int
	ToYear        int
	Apply         bool
}

func main() {
	options := parseOptions()
	if err := validateOptions(options); err != nil {
		fmt.Fprintf(os.Stderr, "invalid options: %v\n", err)
		os.Exit(1)
	}

	config, err := harmonized.LoadAggregationConfig(options.ConfigPath)
	if err != nil {
		fmt.Fprintf(
			os.Stderr,
			"load indicator aggregation config failed: %v\n",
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

	report, err := harmonized.Build(
		ctx,
		pool,
		config,
		harmonized.BuildOptions{
			CrosswalkCode: options.CrosswalkCode,
			FromYear:      int16(options.FromYear),
			ToYear:        int16(options.ToYear),
			Apply:         options.Apply,
		},
	)
	if err != nil {
		fmt.Fprintf(os.Stderr, "build harmonized Gold failed: %v\n", err)
		os.Exit(1)
	}

	printReport(options, report)
}

func parseOptions() options {
	var options options

	flag.StringVar(
		&options.ConfigPath,
		"config",
		"./config/indicator_aggregation_rules.json",
		"path to reviewed indicator aggregation rules",
	)
	flag.StringVar(
		&options.CrosswalkCode,
		"crosswalk",
		"vn_admin_pre_2025_63_to_2025_34",
		"admin area crosswalk code",
	)
	flag.IntVar(
		&options.FromYear,
		"from-year",
		0,
		"first year to rebuild; required",
	)
	flag.IntVar(
		&options.ToYear,
		"to-year",
		0,
		"last year to rebuild; required",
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

func validateOptions(options options) error {
	if strings.TrimSpace(options.CrosswalkCode) == "" {
		return errors.New("crosswalk is required")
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

func printReport(options options, report harmonized.BuildReport) {
	mode := "DRY RUN"
	if report.Applied {
		mode = "APPLIED"
	}

	fmt.Printf("mode: %s\n", mode)
	fmt.Printf("crosswalk: %s\n", options.CrosswalkCode)
	fmt.Printf("year range: %d-%d\n", options.FromYear, options.ToYear)
	fmt.Printf("rules seeded: %d\n", report.RulesSeeded)
	fmt.Printf("  sum: %d\n", report.SumRules)
	fmt.Printf("  ratio: %d\n", report.RatioRules)
	fmt.Printf("  weighted average: %d\n", report.WeightedRules)
	fmt.Printf("  unsupported: %d\n", report.UnsupportedRules)
	fmt.Printf("previous values replaced: %d\n", report.ReplacedValues)
	fmt.Printf("harmonized values: %d\n", report.TotalValues)
	fmt.Printf("  complete: %d\n", report.CompleteValues)
	fmt.Printf("  incomplete: %d\n", report.IncompleteValues)
	fmt.Printf("  blocked: %d\n", report.BlockedValues)
	fmt.Printf("lineage inputs: %d\n", report.LineageInputs)

	if report.Applied {
		fmt.Println("result: harmonized Gold committed")
		return
	}

	fmt.Println("result: dry-run completed; database was not changed")
	fmt.Println("run again with --apply to commit")
}
