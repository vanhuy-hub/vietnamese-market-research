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

	"app/internal/importers/chirps"
	dbplatform "app/internal/platform/database"
	"github.com/joho/godotenv"
)

func main() {
	artifactPath := flag.String("artifact", "", "Silver CHIRPS snapshot directory")
	dryRun := flag.Bool("dry-run", false, "validate artifact without writing PostgreSQL")
	flag.Parse()
	if strings.TrimSpace(*artifactPath) == "" {
		fmt.Fprintln(os.Stderr, "--artifact is required")
		os.Exit(2)
	}
	artifact, err := chirps.LoadArtifact(*artifactPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "validation failed: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf(
		"validated: %d rows, %d areas, admin_level=%d, years=%v, boundary=%s\n",
		len(artifact.Rows), artifact.Manifest.ExpectedAreaCount,
		artifact.Manifest.GeographyAdminLevel, artifact.Manifest.Years,
		artifact.Manifest.Dataset.GeographyBoundarySetCode,
	)
	if *dryRun {
		return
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
	result, err := chirps.Import(ctx, pool, *artifactPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "import failed: %v\n", err)
		os.Exit(1)
	}
	if result.Skipped {
		fmt.Printf("skipped completed import run %d\n", result.ImportRunID)
		return
	}
	fmt.Printf(
		"imported %d rows at admin_level=%d in run %d\n",
		result.InsertedRows,
		result.AdminLevel,
		result.ImportRunID,
	)
}
