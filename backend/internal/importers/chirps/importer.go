package chirps

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type adminArea struct {
	ID         int64
	Code, Name string
}

// Import validates an artifact first, then inserts it in one transaction.
func Import(ctx context.Context, pool *pgxpool.Pool, directory string) (ImportResult, error) {
	artifact, err := LoadArtifact(directory)
	if err != nil {
		return ImportResult{}, err
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return ImportResult{}, fmt.Errorf("begin CHIRPS import: %w", err)
	}
	defer tx.Rollback(context.Background())
	adminLevel := manifestAdminLevel(artifact.Manifest)
	boundarySetID, areas, err := loadAdminAreas(
		ctx,
		tx,
		artifact.Manifest.Dataset.GeographyBoundarySetCode,
		adminLevel,
	)
	if err != nil {
		return ImportResult{}, err
	}
	if len(areas) != artifact.Manifest.ExpectedAreaCount {
		return ImportResult{}, fmt.Errorf(
			"boundary set has %d areas at admin_level=%d; expected %d",
			len(areas),
			adminLevel,
			artifact.Manifest.ExpectedAreaCount,
		)
	}
	for _, row := range artifact.Rows {
		area, ok := areas[row.AdminAreaID]
		if !ok || area.Code != row.GeoCode || area.Name != row.GeoName {
			return ImportResult{}, fmt.Errorf("CSV geography no longer matches admin_area_id=%d", row.AdminAreaID)
		}
	}
	sourceID, err := upsertSource(ctx, tx, artifact.Manifest.Source)
	if err != nil {
		return ImportResult{}, err
	}
	datasetID, err := upsertDataset(ctx, tx, sourceID, boundarySetID, artifact.Manifest.Dataset)
	if err != nil {
		return ImportResult{}, err
	}
	runID, created, err := createRun(ctx, tx, datasetID, artifact)
	if err != nil {
		return ImportResult{}, err
	}
	if !created {
		var status string
		if err := tx.QueryRow(ctx, `SELECT id, status FROM silver.import_runs WHERE dataset_id=$1 AND source_snapshot=$2 AND output_sha256=$3`, datasetID, artifact.Manifest.SourceSnapshot, artifact.Manifest.OutputSHA256).Scan(&runID, &status); err != nil {
			return ImportResult{}, err
		}
		if status != "completed" {
			return ImportResult{}, fmt.Errorf("existing import run has status %q", status)
		}
		return ImportResult{ImportRunID: runID, AdminLevel: adminLevel, Skipped: true}, nil
	}
	copyRows := make([][]any, 0, len(artifact.Rows))
	for _, row := range artifact.Rows {
		var value any
		if strings.TrimSpace(row.Value) != "" {
			var numeric pgtype.Numeric
			if err := numeric.ScanScientific(row.Value); err != nil {
				return ImportResult{}, fmt.Errorf("parse precipitation %q: %w", row.Value, err)
			}
			value = numeric
		}
		var status any
		if strings.TrimSpace(row.Status) != "" {
			status = row.Status
		}
		copyRows = append(copyRows, []any{runID, datasetID, nil, row.AdminAreaID, row.SourceBatch, row.SourceRowIndex, row.PeriodCode, row.PeriodLabel, row.PeriodYear, row.GeoCode, row.GeoName, row.GeoLevel, value, status, row.Dimensions})
	}
	inserted, err := tx.CopyFrom(ctx, pgx.Identifier{"silver", "observations"}, []string{"import_run_id", "dataset_id", "indicator_id", "admin_area_id", "source_batch", "source_row_index", "period_code", "period_label", "period_year", "geo_code", "geo_name", "geo_level", "value", "status", "dimensions"}, pgx.CopyFromRows(copyRows))
	if err != nil {
		return ImportResult{}, fmt.Errorf("copy CHIRPS observations: %w", err)
	}
	if inserted != artifact.Manifest.RowCount {
		return ImportResult{}, fmt.Errorf("inserted %d rows; expected %d", inserted, artifact.Manifest.RowCount)
	}
	command, err := tx.Exec(ctx, `UPDATE silver.import_runs SET status='completed', row_count=$2, completed_at=now() WHERE id=$1 AND status='running'`, runID, inserted)
	if err != nil {
		return ImportResult{}, fmt.Errorf("complete import run: %w", err)
	}
	if command.RowsAffected() != 1 {
		return ImportResult{}, fmt.Errorf("complete import run affected %d rows; expected 1", command.RowsAffected())
	}
	if err := tx.Commit(ctx); err != nil {
		return ImportResult{}, fmt.Errorf("commit CHIRPS import: %w", err)
	}
	return ImportResult{
		ImportRunID: runID, InsertedRows: inserted, AdminLevel: adminLevel,
	}, nil
}

func loadAdminAreas(
	ctx context.Context,
	tx pgx.Tx,
	code string,
	adminLevel int16,
) (int64, map[int64]adminArea, error) {
	rows, err := tx.Query(ctx, `SELECT b.id, a.id, a.code, a.name FROM gis.boundary_sets b JOIN gis.admin_areas a ON a.boundary_set_id=b.id WHERE b.code=$1 AND a.admin_level=$2 AND a.geom IS NOT NULL ORDER BY a.code`, code, adminLevel)
	if err != nil {
		return 0, nil, fmt.Errorf("load boundary set: %w", err)
	}
	defer rows.Close()
	areas := map[int64]adminArea{}
	var boundarySetID int64
	for rows.Next() {
		var area adminArea
		if err := rows.Scan(&boundarySetID, &area.ID, &area.Code, &area.Name); err != nil {
			return 0, nil, err
		}
		areas[area.ID] = area
	}
	if err := rows.Err(); err != nil {
		return 0, nil, err
	}
	if boundarySetID == 0 {
		return 0, nil, fmt.Errorf("boundary set %q not found", code)
	}
	return boundarySetID, areas, nil
}

func upsertSource(ctx context.Context, tx pgx.Tx, source Source) (int64, error) {
	var id int64
	err := tx.QueryRow(ctx, `INSERT INTO catalog.sources(code,name,publisher,base_url,metadata) VALUES($1,$2,$3,$4,$5::jsonb) ON CONFLICT(code) DO UPDATE SET name=EXCLUDED.name,publisher=EXCLUDED.publisher,base_url=EXCLUDED.base_url,metadata=EXCLUDED.metadata,updated_at=now() RETURNING id`, source.Code, source.Name, source.Publisher, source.BaseURL, string(source.Metadata)).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("upsert CHIRPS source: %w", err)
	}
	return id, nil
}

func upsertDataset(ctx context.Context, tx pgx.Tx, sourceID, boundarySetID int64, dataset Dataset) (int64, error) {
	dimensions, _ := json.Marshal(dataset.Dimensions)
	var id int64
	err := tx.QueryRow(ctx, `INSERT INTO catalog.datasets(source_id,source_database,source_table,title,domain,dimensions,metadata,geography_boundary_set_id) VALUES($1,$2,$3,$4,$5,$6::jsonb,$7::jsonb,$8) ON CONFLICT(source_id,source_database,source_table) DO UPDATE SET title=EXCLUDED.title,domain=EXCLUDED.domain,dimensions=EXCLUDED.dimensions,metadata=EXCLUDED.metadata,geography_boundary_set_id=EXCLUDED.geography_boundary_set_id,is_active=true,updated_at=now() RETURNING id`, sourceID, dataset.SourceDatabase, dataset.SourceTable, dataset.Title, dataset.Domain, string(dimensions), string(dataset.Metadata), boundarySetID).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("upsert CHIRPS dataset: %w", err)
	}
	return id, nil
}

func createRun(ctx context.Context, tx pgx.Tx, datasetID int64, artifact Artifact) (int64, bool, error) {
	metadata, _ := json.Marshal(map[string]any{"artifact_manifest_path": artifact.ManifestPath, "boundary_set_code": artifact.Manifest.Dataset.GeographyBoundarySetCode, "admin_level": manifestAdminLevel(artifact.Manifest), "validated_rows": len(artifact.Rows)})
	var id int64
	err := tx.QueryRow(ctx, `INSERT INTO silver.import_runs(dataset_id,source_snapshot,source_manifest_path,source_manifest_sha256,source_metadata_sha256,output_path,output_sha256,expected_cells,row_count,include_nulls,status,metadata,started_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,NULL,$9,'running',$10::jsonb,now()) ON CONFLICT(dataset_id,source_snapshot,output_sha256) DO NOTHING RETURNING id`, datasetID, artifact.Manifest.SourceSnapshot, artifact.SourceManifestPath, artifact.Manifest.SourceManifestSHA256, artifact.Manifest.SourceMetadataSHA256, artifact.OutputPath, artifact.Manifest.OutputSHA256, artifact.Manifest.ExpectedCells, artifact.Manifest.IncludeNulls, string(metadata)).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("create CHIRPS import run: %w", err)
	}
	return id, true, nil
}
