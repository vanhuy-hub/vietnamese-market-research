package main

import (
	"context"
	"errors"
	"strings"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	rag_embed "app/internal/rag/embed"

	"github.com/joho/godotenv"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run() error {
	opts := parseOptions()
	_ = godotenv.Load()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if opts.AliasBackfill {
		if strings.TrimSpace(opts.InputPath)!="" {
			return errors.New("-backfill-aliases and -input cannot be used together")
		}
		result, err := rag_embed.BackfillNameAliases(ctx, os.Getenv("DATABASE_URL"))
		if err != nil {
			return err
		}
		fmt.Printf("ready documents scanned: %d\nname aliases inserted: %d\n", result.DocumentsScanned, result.AliasesInserted)
		return nil
	}

	result, err := rag_embed.Import(ctx, opts, rag_embed.ImportConfig{
		DatabaseURL:  os.Getenv("DATABASE_URL"),
		GoogleAPIKey: os.Getenv("GOOGLE_API_KEY"),
		Progress:     os.Stdout,
	})
	if err != nil {
		return err
	}

	fmt.Printf("document: %s\n", result.DocumentID)
	fmt.Printf("chunks processed: %d\n", result.ChunksProcessed)
	fmt.Printf("embeddings created or updated: %d\n", result.EmbeddingsWritten)
	fmt.Printf("embeddings reused: %d\n", result.EmbeddingsReused)
	return nil
}
