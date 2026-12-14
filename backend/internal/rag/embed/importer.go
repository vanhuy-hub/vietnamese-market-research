package rag_embed

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// ImportConfig supplies the connections and optional progress output for Import.
type ImportConfig struct {
	DatabaseURL  string
	GoogleAPIKey string
	Progress     io.Writer
}

// ImportResult summarizes an import that committed successfully.
type ImportResult struct {
	DocumentID        string
	ChunksProcessed   int
	EmbeddingsWritten int
	EmbeddingsReused  int
}

// Import embeds missing or changed chunks and commits each successful batch.
func Import(
	ctx context.Context,
	opts ImportOptions,
	config ImportConfig,
) (result ImportResult, returnErr error) {
	if err := validateOptions(opts); err != nil {
		return ImportResult{}, err
	}

	databaseURL := strings.TrimSpace(config.DatabaseURL)
	if databaseURL == "" {
		return ImportResult{}, errors.New("DATABASE_URL is required")
	}

	apiKey := strings.TrimSpace(config.GoogleAPIKey)
	if apiKey == "" {
		return ImportResult{}, errors.New("GOOGLE_API_KEY is required")
	}

	payload, err := readChunkFile(opts.InputPath)
	if err != nil {
		return ImportResult{}, fmt.Errorf(
			"read chunks file: %w",
			err,
		)
	}

	if opts.DocumentNumber == "" {
		opts.DocumentNumber = payload.DocumentID
	}

	prepared, err := prepareChunks(payload)
	if err != nil {
		return ImportResult{}, err
	}

	pool, err := openDatabase(ctx, databaseURL)
	if err != nil {
		return ImportResult{}, err
	}
	defer pool.Close()

	existingHashes, err := loadExistingHashes(
		ctx,
		pool,
		embeddingModel,
		prepared,
	)
	if err != nil {
		return ImportResult{}, err
	}

	pending, reused := partitionChunks(
		prepared,
		existingHashes,
	)

	importStarted := false

	defer func() {
		if returnErr == nil || !importStarted {
			return
		}

		failureCtx, cancel := context.WithTimeout(
			context.Background(),
			5*time.Second,
		)
		defer cancel()

		_ = markImportFailed(
			failureCtx,
			pool,
			payload.DocumentID,
			returnErr,
		)
	}()

	if err := persistImportStart(
		ctx,
		pool,
		opts,
		payload,
		reused,
	); err != nil {
		return ImportResult{}, fmt.Errorf(
			"start import: %w",
			err,
		)
	}

	importStarted = true

	client := &geminiEmbeddingClient{
		apiKey: apiKey,
		httpClient: &http.Client{
			Timeout: 90 * time.Second,
		},
	}

	for start := 0; start < len(pending); start += opts.BatchSize {
		end := min(start+opts.BatchSize, len(pending))
		batch := pending[start:end]

		vectors, err := embedBatch(ctx, client, batch)
		if err != nil {
			return ImportResult{}, fmt.Errorf(
				"embed batch %d-%d: %w",
				start+1,
				end,
				err,
			)
		}

		if err := persistEmbeddingBatch(
			ctx,
			pool,
			batch,
			vectors,
		); err != nil {
			return ImportResult{}, fmt.Errorf(
				"save batch %d-%d: %w",
				start+1,
				end,
				err,
			)
		}

		if config.Progress != nil {
			fmt.Fprintf(
				config.Progress,
				"saved %d/%d pending chunks\n",
				end,
				len(pending),
			)
		}

		if end < len(pending) {
			select {
			case <-ctx.Done():
				return ImportResult{}, ctx.Err()
			case <-time.After(15 * time.Second):
			}
		}
	}

	if err := finalizeImport(
		ctx,
		pool,
		payload.DocumentID,
		prepared,
	); err != nil {
		return ImportResult{}, fmt.Errorf(
			"finalize import: %w",
			err,
		)
	}

	return ImportResult{
		DocumentID:        payload.DocumentID,
		ChunksProcessed:   len(prepared),
		EmbeddingsWritten: len(pending),
		EmbeddingsReused:  len(reused),
	}, nil
}
