// Package osm hợp nhất staging osm2pgsql vào các bảng GIS phục vụ API bản đồ.
package osm

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Options struct {
	PBFPath         string
	BoundarySetCode string
	SourceSnapshot  string
}

type StagingCounts struct {
	Points           int64
	Lines            int64
	PolygonWays      int64
	PolygonRelations int64
}

func (counts StagingCounts) Total() int64 {
	return counts.Points + counts.Lines + counts.PolygonWays + counts.PolygonRelations
}

type Report struct {
	ImportRunID      int64
	SourceSnapshot   string
	SourceSHA256     string
	StagedFeatures   int64
	ActiveFeatures   int64
	FeatureAreaLinks int64
	Skipped          bool
}

// ValidateInput kiểm tra file PBF và trả snapshot/checksum dùng cho idempotency.
func ValidateInput(options Options) (string, string, error) {
	path := strings.TrimSpace(options.PBFPath)
	if path == "" {
		return "", "", errors.New("PBF path is required")
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", "", fmt.Errorf("stat PBF: %w", err)
	}
	if info.IsDir() || info.Size() == 0 || !strings.HasSuffix(strings.ToLower(path), ".osm.pbf") {
		return "", "", errors.New("PBF must be a non-empty .osm.pbf file")
	}
	snapshot := strings.TrimSpace(options.SourceSnapshot)
	if snapshot == "" {
		name := filepath.Base(path)
		snapshot = strings.TrimSuffix(strings.TrimSuffix(name, ".pbf"), ".osm")
	}
	if snapshot == "" {
		return "", "", errors.New("source snapshot is blank")
	}
	checksum, err := sha256File(path)
	if err != nil {
		return "", "", err
	}
	return snapshot, checksum, nil
}

// InspectStaging xác nhận bốn bảng Flex tồn tại và có dữ liệu đã lọc.
func InspectStaging(ctx context.Context, pool *pgxpool.Pool) (StagingCounts, error) {
	const query = `
		SELECT
			(SELECT count(*) FROM osm_stage.selected_points),
			(SELECT count(*) FROM osm_stage.selected_lines),
			(SELECT count(*) FROM osm_stage.selected_polygon_ways),
			(SELECT count(*) FROM osm_stage.selected_polygon_relations)
	`
	var counts StagingCounts
	if err := pool.QueryRow(ctx, query).Scan(
		&counts.Points,
		&counts.Lines,
		&counts.PolygonWays,
		&counts.PolygonRelations,
	); err != nil {
		return StagingCounts{}, fmt.Errorf(
			"inspect osm_stage; run osm2pgsql Flex first: %w",
			err,
		)
	}
	if counts.Total() == 0 {
		return StagingCounts{}, errors.New("osm_stage contains no selected features")
	}
	return counts, nil
}

// Import hợp nhất staging, vô hiệu hóa feature cũ và xây lại liên kết 34 tỉnh.
func Import(ctx context.Context, pool *pgxpool.Pool, options Options) (Report, error) {
	snapshot, checksum, err := ValidateInput(options)
	if err != nil {
		return Report{}, err
	}
	staging, err := InspectStaging(ctx, pool)
	if err != nil {
		return Report{}, err
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return Report{}, fmt.Errorf("begin OSM import: %w", err)
	}
	defer tx.Rollback(context.Background())

	sourceID, err := upsertSource(ctx, tx)
	if err != nil {
		return Report{}, err
	}
	boundarySetID, provinceCount, err := resolveBoundarySet(ctx, tx, options.BoundarySetCode)
	if err != nil {
		return Report{}, err
	}
	if provinceCount != 34 {
		return Report{}, fmt.Errorf("boundary set has %d province geometries; expected 34", provinceCount)
	}
	runID, created, err := createRun(
		ctx, tx, sourceID, boundarySetID, snapshot,
		options.PBFPath, checksum, staging,
	)
	if err != nil {
		return Report{}, err
	}
	if !created {
		var status string
		var active, links int64
		err := tx.QueryRow(ctx, `
			SELECT status, COALESCE(active_feature_count, 0),
			       COALESCE(feature_area_link_count, 0)
			FROM gis.osm_import_runs
			WHERE id = $1
		`, runID).Scan(&status, &active, &links)
		if err != nil {
			return Report{}, fmt.Errorf("read existing OSM run: %w", err)
		}
		if status != "completed" {
			return Report{}, fmt.Errorf("existing OSM run has status %q", status)
		}
		return Report{runID, snapshot, checksum, staging.Total(), active, links, true}, nil
	}

	if err := deactivateMissing(ctx, tx); err != nil {
		return Report{}, err
	}
	if err := upsertFeatures(ctx, tx, runID, snapshot); err != nil {
		return Report{}, err
	}
	links, err := rebuildAreaLinks(ctx, tx, boundarySetID)
	if err != nil {
		return Report{}, err
	}
	var active int64
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM gis.osm_features WHERE is_active`).Scan(&active); err != nil {
		return Report{}, fmt.Errorf("count active OSM features: %w", err)
	}
	command, err := tx.Exec(ctx, `
		UPDATE gis.osm_import_runs
		SET status='completed', active_feature_count=$2,
		    feature_area_link_count=$3, completed_at=now(), error_message=NULL
		WHERE id=$1 AND status='running'
	`, runID, active, links)
	if err != nil {
		return Report{}, fmt.Errorf("complete OSM import: %w", err)
	}
	if command.RowsAffected() != 1 {
		return Report{}, errors.New("OSM import run was not in running state")
	}
	if err := tx.Commit(ctx); err != nil {
		return Report{}, fmt.Errorf("commit OSM import: %w", err)
	}
	return Report{runID, snapshot, checksum, staging.Total(), active, links, false}, nil
}

func upsertSource(ctx context.Context, tx pgx.Tx) (int64, error) {
	metadata, _ := json.Marshal(map[string]any{
		"format":      "OpenStreetMap PBF",
		"license":     "ODbL 1.0",
		"attribution": "© OpenStreetMap contributors",
	})
	var id int64
	err := tx.QueryRow(ctx, `
		INSERT INTO catalog.sources(code,name,publisher,base_url,metadata)
		VALUES('openstreetmap','OpenStreetMap','OpenStreetMap contributors',
		       'https://www.openstreetmap.org',$1::jsonb)
		ON CONFLICT(code) DO UPDATE SET
			name=EXCLUDED.name, publisher=EXCLUDED.publisher,
			base_url=EXCLUDED.base_url, metadata=EXCLUDED.metadata,
			updated_at=now()
		RETURNING id
	`, string(metadata)).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("upsert OSM catalog source: %w", err)
	}
	return id, nil
}

func resolveBoundarySet(ctx context.Context, tx pgx.Tx, code string) (int64, int, error) {
	if strings.TrimSpace(code) == "" {
		return 0, 0, errors.New("boundary set code is required")
	}
	var id int64
	var count int
	err := tx.QueryRow(ctx, `
		SELECT b.id, count(a.id)
		FROM gis.boundary_sets b
		LEFT JOIN gis.admin_areas a
		  ON a.boundary_set_id=b.id AND a.admin_level=1 AND a.geom IS NOT NULL
		WHERE b.code=$1
		GROUP BY b.id
	`, code).Scan(&id, &count)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, 0, fmt.Errorf("boundary set %q not found", code)
	}
	if err != nil {
		return 0, 0, fmt.Errorf("resolve boundary set: %w", err)
	}
	return id, count, nil
}

func createRun(
	ctx context.Context,
	tx pgx.Tx,
	sourceID, boundarySetID int64,
	snapshot, path, checksum string,
	counts StagingCounts,
) (int64, bool, error) {
	metadata, _ := json.Marshal(map[string]any{
		"staging_points":            counts.Points,
		"staging_lines":             counts.Lines,
		"staging_polygon_ways":      counts.PolygonWays,
		"staging_polygon_relations": counts.PolygonRelations,
	})
	var id int64
	err := tx.QueryRow(ctx, `
		INSERT INTO gis.osm_import_runs(
			source_id,boundary_set_id,source_snapshot,source_path,
			source_sha256,status,staged_feature_count,metadata
		)
		VALUES($1,$2,$3,$4,$5,'running',$6,$7::jsonb)
		ON CONFLICT(source_id,boundary_set_id,source_sha256) DO NOTHING
		RETURNING id
	`, sourceID, boundarySetID, snapshot, path, checksum, counts.Total(), string(metadata)).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		err = tx.QueryRow(ctx, `
			SELECT id FROM gis.osm_import_runs
			WHERE source_id=$1 AND boundary_set_id=$2 AND source_sha256=$3
		`, sourceID, boundarySetID, checksum).Scan(&id)
		return id, false, err
	}
	if err != nil {
		return 0, false, fmt.Errorf("create OSM import run: %w", err)
	}
	return id, true, nil
}

const stagedFeaturesSQL = `
	SELECT 'n'::char(1) AS osm_type, osm_id, feature_type, subtype,
	       name, COALESCE(tags, '{}'::jsonb) AS tags, geom
	FROM osm_stage.selected_points
	UNION ALL
	SELECT 'w'::char(1), osm_id, feature_type, subtype,
	       name, COALESCE(tags, '{}'::jsonb), geom
	FROM osm_stage.selected_lines
	UNION ALL
	SELECT 'w'::char(1), osm_id, feature_type, subtype,
	       name, COALESCE(tags, '{}'::jsonb), geom
	FROM osm_stage.selected_polygon_ways
	UNION ALL
	SELECT 'r'::char(1), osm_id, feature_type, subtype,
	       name, COALESCE(tags, '{}'::jsonb), geom
	FROM osm_stage.selected_polygon_relations
`

func deactivateMissing(ctx context.Context, tx pgx.Tx) error {
	query := `
		WITH staged AS (` + stagedFeaturesSQL + `)
		UPDATE gis.osm_features feature
		SET is_active=false, last_seen_at=now()
		WHERE feature.is_active
		  AND NOT EXISTS (
			SELECT 1 FROM staged
			WHERE staged.osm_type=feature.osm_type
			  AND staged.osm_id=feature.osm_id
			  AND staged.feature_type=feature.feature_type
		  )
	`
	if _, err := tx.Exec(ctx, query); err != nil {
		return fmt.Errorf("deactivate missing OSM features: %w", err)
	}
	return nil
}

func upsertFeatures(ctx context.Context, tx pgx.Tx, runID int64, snapshot string) error {
	query := `
		WITH staged AS (` + stagedFeaturesSQL + `)
		INSERT INTO gis.osm_features(
			current_import_run_id,osm_type,osm_id,feature_type,subtype,
			name,tags,geom,source_snapshot,is_active,last_seen_at
		)
		SELECT $1,osm_type,osm_id,feature_type,NULLIF(btrim(subtype),''),
		       NULLIF(btrim(name),''),tags,ST_Force2D(geom),$2,true,now()
		FROM staged
		WHERE geom IS NOT NULL AND NOT ST_IsEmpty(geom) AND ST_IsValid(geom)
		ON CONFLICT(osm_type,osm_id,feature_type) DO UPDATE SET
			current_import_run_id=EXCLUDED.current_import_run_id,
			subtype=EXCLUDED.subtype,name=EXCLUDED.name,tags=EXCLUDED.tags,
			geom=EXCLUDED.geom,source_snapshot=EXCLUDED.source_snapshot,
			is_active=true,last_seen_at=now()
	`
	if _, err := tx.Exec(ctx, query, runID, snapshot); err != nil {
		return fmt.Errorf("upsert selected OSM features: %w", err)
	}
	return nil
}

func rebuildAreaLinks(ctx context.Context, tx pgx.Tx, boundarySetID int64) (int64, error) {
	if _, err := tx.Exec(ctx, `
		DELETE FROM gis.osm_feature_admin_areas WHERE boundary_set_id=$1
	`, boundarySetID); err != nil {
		return 0, fmt.Errorf("clear OSM province links: %w", err)
	}
	command, err := tx.Exec(ctx, `
		INSERT INTO gis.osm_feature_admin_areas(
			feature_id,admin_area_id,boundary_set_id,
			intersection_length_km,intersection_area_km2
		)
		SELECT
			feature.id, area.id, area.boundary_set_id,
			CASE WHEN ST_Dimension(feature.geom)=1 THEN
				ST_Length(ST_CollectionExtract(intersection.geom,2)::geography)/1000
			END,
			CASE WHEN ST_Dimension(feature.geom)=2 THEN
				ST_Area(ST_CollectionExtract(intersection.geom,3)::geography)/1000000
			END
		FROM gis.osm_features feature
		JOIN gis.admin_areas area
		  ON area.boundary_set_id=$1 AND area.admin_level=1
		 AND area.geom IS NOT NULL AND ST_Intersects(feature.geom,area.geom)
		CROSS JOIN LATERAL (
			SELECT ST_Intersection(feature.geom,area.geom) AS geom
		) intersection
		WHERE feature.is_active
		  AND (
			(ST_Dimension(feature.geom)=0 AND ST_Covers(area.geom,feature.geom))
			OR (ST_Dimension(feature.geom)=1 AND
			    NOT ST_IsEmpty(ST_CollectionExtract(intersection.geom,2)))
			OR (ST_Dimension(feature.geom)=2 AND
			    NOT ST_IsEmpty(ST_CollectionExtract(intersection.geom,3)))
		  )
	`, boundarySetID)
	if err != nil {
		return 0, fmt.Errorf("build OSM province links: %w", err)
	}
	return command.RowsAffected(), nil
}

func sha256File(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("open PBF for checksum: %w", err)
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", fmt.Errorf("hash PBF: %w", err)
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}
