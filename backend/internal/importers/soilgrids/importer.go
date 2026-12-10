package soilgrids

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
	ID   int64
	Code string
	Name string
}

// Import kiểm tra artifact, resolve mã tỉnh và ghi toàn bộ snapshot trong một transaction.
func Import(ctx context.Context, pool *pgxpool.Pool, directory string) (ImportResult, error) {
	artifact, err := LoadArtifact(directory)
	if err != nil {
		return ImportResult{}, err
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return ImportResult{}, fmt.Errorf("begin SoilGrids import: %w", err)
	}
	defer tx.Rollback(context.Background())
	adminLevel := manifestAdminLevel(artifact.Manifest)
	boundarySetID, areas, err := loadAdminAreas(
		ctx, tx, artifact.Manifest.Dataset.GeographyBoundarySetCode, adminLevel,
	)
	if err != nil {
		return ImportResult{}, err
	}
	if len(areas) != artifact.Manifest.ExpectedAreaCount {
		return ImportResult{}, fmt.Errorf(
			"boundary set has %d areas at admin_level=%d; expected %d",
			len(areas), adminLevel, artifact.Manifest.ExpectedAreaCount,
		)
	}
	resolvedIDs := make(map[string]int64, len(areas))
	for _, row := range artifact.Rows {
		area, ok := areas[row.GeoCode]
		if !ok || area.Name != row.GeoName {
			return ImportResult{}, fmt.Errorf(
				"CSV geography does not match boundary set: code=%q name=%q",
				row.GeoCode, row.GeoName,
			)
		}
		resolvedIDs[row.GeoCode] = area.ID
	}
	sourceID, err := upsertSource(ctx, tx, artifact.Manifest.Source)
	if err != nil {
		return ImportResult{}, err
	}
	datasetID, err := upsertDataset(
		ctx, tx, sourceID, boundarySetID, artifact.Manifest.Dataset,
	)
	if err != nil {
		return ImportResult{}, err
	}
	runID, created, err := createRun(ctx, tx, datasetID, artifact)
	if err != nil {
		return ImportResult{}, err
	}
	if !created {
		var status string
		if err := tx.QueryRow(ctx, `
			SELECT id, status FROM silver.import_runs
			WHERE dataset_id=$1 AND source_snapshot=$2 AND output_sha256=$3
		`, datasetID, artifact.Manifest.SourceSnapshot, artifact.Manifest.OutputSHA256).Scan(
			&runID, &status,
		); err != nil {
			return ImportResult{}, fmt.Errorf("read existing SoilGrids run: %w", err)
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
				return ImportResult{}, fmt.Errorf("parse soil value %q: %w", row.Value, err)
			}
			value = numeric
		}
		var status any
		if strings.TrimSpace(row.Status) != "" {
			status = row.Status
		}
		copyRows = append(copyRows, []any{
			runID, datasetID, nil, resolvedIDs[row.GeoCode],
			row.SourceBatch, row.SourceRowIndex,
			nil, nil, nil,
			row.GeoCode, row.GeoName, row.GeoLevel,
			value, status, row.Dimensions,
		})
	}
	inserted, err := tx.CopyFrom(
		ctx,
		pgx.Identifier{"silver", "observations"},
		[]string{
			"import_run_id", "dataset_id", "indicator_id", "admin_area_id",
			"source_batch", "source_row_index", "period_code", "period_label",
			"period_year", "geo_code", "geo_name", "geo_level", "value",
			"status", "dimensions",
		},
		pgx.CopyFromRows(copyRows),
	)
	if err != nil {
		return ImportResult{}, fmt.Errorf("copy SoilGrids observations: %w", err)
	}
	if inserted != artifact.Manifest.RowCount {
		return ImportResult{}, fmt.Errorf(
			"inserted %d rows; expected %d", inserted, artifact.Manifest.RowCount,
		)
	}
	command, err := tx.Exec(ctx, `
		UPDATE silver.import_runs
		SET status='completed', row_count=$2, completed_at=now(), error_message=NULL
		WHERE id=$1 AND status='running'
	`, runID, inserted)
	if err != nil {
		return ImportResult{}, fmt.Errorf("complete SoilGrids import: %w", err)
	}
	if command.RowsAffected() != 1 {
		return ImportResult{}, errors.New("SoilGrids import run was not in running state")
	}
	if err := tx.Commit(ctx); err != nil {
		return ImportResult{}, fmt.Errorf("commit SoilGrids import: %w", err)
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
) (int64, map[string]adminArea, error) {
	rows, err := tx.Query(ctx, `
		SELECT boundary_set.id, area.id, area.code, area.name
		FROM gis.boundary_sets boundary_set
		JOIN gis.admin_areas area ON area.boundary_set_id=boundary_set.id
		WHERE boundary_set.code=$1 AND area.admin_level=$2 AND area.geom IS NOT NULL
		ORDER BY area.code
	`, code, adminLevel)
	if err != nil {
		return 0, nil, fmt.Errorf("load SoilGrids boundary set: %w", err)
	}
	defer rows.Close()
	areas := map[string]adminArea{}
	var boundarySetID int64
	for rows.Next() {
		var area adminArea
		if err := rows.Scan(&boundarySetID, &area.ID, &area.Code, &area.Name); err != nil {
			return 0, nil, err
		}
		if _, exists := areas[area.Code]; exists {
			return 0, nil, fmt.Errorf("duplicate admin area code %q", area.Code)
		}
		areas[area.Code] = area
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
	err := tx.QueryRow(ctx, `
		INSERT INTO catalog.sources(code,name,publisher,base_url,metadata)
		VALUES($1,$2,$3,$4,$5::jsonb)
		ON CONFLICT(code) DO UPDATE SET
			name=EXCLUDED.name,publisher=EXCLUDED.publisher,
			base_url=EXCLUDED.base_url,metadata=EXCLUDED.metadata,updated_at=now()
		RETURNING id
	`, source.Code, source.Name, source.Publisher, source.BaseURL, string(source.Metadata)).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("upsert SoilGrids source: %w", err)
	}
	return id, nil
}

func upsertDataset(
	ctx context.Context,
	tx pgx.Tx,
	sourceID, boundarySetID int64,
	dataset Dataset,
) (int64, error) {
	dimensions, err := json.Marshal(dataset.Dimensions)
	if err != nil {
		return 0, fmt.Errorf("encode SoilGrids dimensions: %w", err)
	}
	var id int64
	err = tx.QueryRow(ctx, `
		INSERT INTO catalog.datasets(
			source_id,source_database,source_table,title,domain,
			dimensions,metadata,geography_boundary_set_id
		)
		VALUES($1,$2,$3,$4,$5,$6::jsonb,$7::jsonb,$8)
		ON CONFLICT(source_id,source_database,source_table) DO UPDATE SET
			title=EXCLUDED.title,domain=EXCLUDED.domain,
			dimensions=EXCLUDED.dimensions,metadata=EXCLUDED.metadata,
			geography_boundary_set_id=EXCLUDED.geography_boundary_set_id,
			is_active=true,updated_at=now()
		RETURNING id
	`, sourceID, dataset.SourceDatabase, dataset.SourceTable, dataset.Title,
		dataset.Domain, string(dimensions), string(dataset.Metadata), boundarySetID,
	).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("upsert SoilGrids dataset: %w", err)
	}
	return id, nil
}

func createRun(
	ctx context.Context,
	tx pgx.Tx,
	datasetID int64,
	artifact Artifact,
) (int64, bool, error) {
	metadata, _ := json.Marshal(map[string]any{
		"artifact_manifest_path": artifact.ManifestPath,
		"boundary_set_code":      artifact.Manifest.Dataset.GeographyBoundarySetCode,
		"property_codes":         artifact.Manifest.PropertyCodes,
		"admin_level":            manifestAdminLevel(artifact.Manifest),
		"validated_rows":         len(artifact.Rows),
	})
	var id int64
	err := tx.QueryRow(ctx, `
		INSERT INTO silver.import_runs(
			dataset_id,source_snapshot,source_manifest_path,
			source_manifest_sha256,source_metadata_sha256,
			output_path,output_sha256,expected_cells,row_count,
			include_nulls,status,metadata,started_at
		)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,NULL,$9,'running',$10::jsonb,now())
		ON CONFLICT(dataset_id,source_snapshot,output_sha256) DO NOTHING
		RETURNING id
	`, datasetID, artifact.Manifest.SourceSnapshot, artifact.SourceManifestPath,
		artifact.Manifest.SourceManifestSHA256, artifact.Manifest.SourceMetadataSHA256,
		artifact.OutputPath, artifact.Manifest.OutputSHA256,
		artifact.Manifest.ExpectedCells, artifact.Manifest.IncludeNulls, string(metadata),
	).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("create SoilGrids import run: %w", err)
	}
	return id, true, nil
}
