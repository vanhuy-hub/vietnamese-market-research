package planning

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"

	dbgen "app/internal/platform/database/sqlc"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func Run(ctx context.Context, pool *pgxpool.Pool,
	dir string, apply bool, out io.Writer) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()

	m, manifestHash, err := loadManifest(root)
	if err != nil {
		return err
	}

	if apply {
		if pool == nil {
			return fmt.Errorf("database pool required")
		}
		count, err := dbgen.New(pool).CountPlanningWards(ctx)
		if err != nil {
			return err
		}
		if count != 94 {
			return fmt.Errorf("expected 94 Da Nang wards, got %d", count)
		}
	}

	for _, id := range m.RequestedLayers {
		if err := ctx.Err(); err != nil {
			return err
		}
		l := m.Layers[strconv.Itoa(id)]
		meta, err := readVerified(root, l.Metadata, l.MetadataSHA)
		if err != nil {
			return err
		}
		var descriptor struct {
			ID           int    `json:"id"`
			GeometryType string `json:"geometryType"`
		}
		if err = json.Unmarshal(meta, &descriptor); err != nil {
			return err
		}
		if descriptor.ID != l.ID || descriptor.GeometryType != l.GeometryType {
			return fmt.Errorf("layer metadata mismatch: %d", id)
		}

		if !apply {
			count := 0
			err = walkBatches(root, l, func(rows []featureRow) error {
				if err := ctx.Err(); err != nil {
					return err
				}
				count += len(rows)
				return nil
			})
			if err != nil {
				return err
			}
			fmt.Fprintf(out, "dry-run layer=%d rows=%d missing_geometry=%d\n",
				id, count, l.GeometryIssueCount)
			continue
		}

		err = importLayer(ctx, pool, root, l, meta, manifestHash, out)
		if err != nil {
			return fmt.Errorf("layer %d: %w", id, err)
		}
	}
	return nil
}

func importLayer(ctx context.Context, pool *pgxpool.Pool,
	root *os.Root, l layer, metadata []byte,
	manifestHash string, out io.Writer) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	q := dbgen.New(tx)
	params, err := json.Marshal(map[string]any{
		"layer_id":        l.ID,
		"manifest_sha256": manifestHash,
		"source_url":      l.SourceURL,
		"captured_at":     l.CompletedAt,
		"expected_count":  l.ExpectedCount,
		"metadata":        json.RawMessage(metadata),
	})
	if err != nil {
		return err
	}

	runID, err := q.CreatePlanningRun(ctx, string(params))
	if errors.Is(err, pgx.ErrNoRows) {
		fmt.Fprintf(out, "layer=%d already imported; skipped\n", l.ID)
		return nil
	}
	if err != nil {
		return err
	}

	inserted := int64(0)
	err = walkBatches(root, l, func(rows []featureRow) error {
		payload, err := json.Marshal(map[string]any{
			"run_id": runID,
			"rows":   rows,
		})
		if err != nil {
			return err
		}
		n, err := q.InsertPlanningBatch(ctx, string(payload))
		if err != nil {
			return err
		}
		if n != int64(len(rows)) {
			return fmt.Errorf("batch inserted %d/%d rows", n, len(rows))
		}
		inserted += n
		if inserted%5000 == 0 || inserted == int64(l.ExpectedCount) {
			fmt.Fprintf(out, "layer=%d inserted=%d/%d (not committed)\n",
				l.ID, inserted, l.ExpectedCount)
		}
		return nil
	})
	if err != nil {
		return err
	}

	stats, err := q.GetPlanningRunStats(ctx, runID)
	if err != nil {
		return err
	}
	if inserted != int64(l.ExpectedCount) ||
		stats.Total != inserted || stats.Missing != int64(l.GeometryIssueCount) {
		return fmt.Errorf("database count mismatch")
	}

	links, err := q.LinkPlanningRunToWards(ctx, runID)
	if err != nil {
		return err
	}

	if err = tx.Commit(ctx); err != nil {
		return err
	}
	fmt.Fprintf(out, "committed layer=%d run=%d total=%d valid=%d missing=%d invalid=%d links=%d\n",
		l.ID, runID, stats.Total, stats.Valid, stats.Missing, stats.Invalid, links)
	return nil
}
