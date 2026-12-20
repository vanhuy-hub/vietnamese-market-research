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
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Options struct {
	PBFPath         string
	BoundarySetCode string
	SourceSnapshot  string
	SnapshotDate    string
	AdminLevels     []int16
}

const ProcessorVersion = "osm-selected-features-v3"

type StagingCounts struct {
	Points           int64
	Lines            int64
	PolygonWays      int64
	PolygonRelations int64
	ByFeatureType    map[string]int64
}

func (counts StagingCounts) Total() int64 {
	return counts.Points + counts.Lines + counts.PolygonWays + counts.PolygonRelations
}

func (counts StagingCounts) FeatureTypes() []string {
	types := make([]string, 0, len(counts.ByFeatureType))
	for featureType := range counts.ByFeatureType {
		types = append(types, featureType)
	}
	sort.Strings(types)
	return types
}

type Report struct {
	ImportRunID       int64
	SourceSnapshot    string
	SourceSHA256      string
	StagedFeatures    int64
	ActiveFeatures    int64
	FeatureAreaLinks  int64
	ProvinceLinks     int64
	WardLinks         int64
	Skipped           bool
	RebuiltLinks      bool
	ProcessorVersion  string
	ArchiveSnapshotID int64
}

type LinkCounts struct {
	Province int64
	Ward     int64
}

func (counts LinkCounts) Total() int64 {
	return counts.Province + counts.Ward
}

// ValidateInput kiểm tra file PBF và trả snapshot/checksum dùng cho idempotency.
func ValidateInput(options Options) (string, string, error) {
	if _, err := parseSnapshotDate(options.SnapshotDate); err != nil {
		return "", "", err
	}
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
			(SELECT count(*) FROM osm_stage.selected_lines) +
			(SELECT count(*) FROM osm_stage.local_transport_lines),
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
	rows, err := pool.Query(ctx, `
		WITH staged AS (
			SELECT feature_type FROM osm_stage.selected_points
			UNION ALL
			SELECT feature_type FROM osm_stage.selected_lines
			UNION ALL
			SELECT feature_type FROM osm_stage.local_transport_lines
			UNION ALL
			SELECT feature_type FROM osm_stage.selected_polygon_ways
			UNION ALL
			SELECT feature_type FROM osm_stage.selected_polygon_relations
		)
		SELECT feature_type, count(*)
		FROM staged
		GROUP BY feature_type
		ORDER BY feature_type
	`)
	if err != nil {
		return StagingCounts{}, fmt.Errorf("count osm_stage feature types: %w", err)
	}
	defer rows.Close()
	counts.ByFeatureType = make(map[string]int64)
	for rows.Next() {
		var featureType string
		var count int64
		if err := rows.Scan(&featureType, &count); err != nil {
			return StagingCounts{}, fmt.Errorf("scan osm_stage feature type count: %w", err)
		}
		counts.ByFeatureType[featureType] = count
	}
	if err := rows.Err(); err != nil {
		return StagingCounts{}, fmt.Errorf("read osm_stage feature type counts: %w", err)
	}
	return counts, nil
}

// Import hợp nhất staging, làm mới các phép giao với địa giới đã liên kết và lưu bản chụp nếu biết ngày nguồn.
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
	if err := lockWriter(ctx, tx); err != nil {
		return Report{}, err
	}
	snapshotDate, err := parseSnapshotDate(options.SnapshotDate)
	if err != nil {
		return Report{}, err
	}

	sourceID, err := upsertSource(ctx, tx)
	if err != nil {
		return Report{}, err
	}
	boundarySetID, areaCounts, err := resolveBoundarySet(ctx, tx, options.BoundarySetCode)
	if err != nil {
		return Report{}, err
	}
	levels, err := normalizeAdminLevels(options.AdminLevels)
	if err != nil {
		return Report{}, err
	}
	for _, level := range levels {
		if areaCounts[level] == 0 {
			return Report{}, fmt.Errorf(
				"boundary set has no geometry for admin_level=%d",
				level,
			)
		}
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
		report := Report{
			ImportRunID: runID, SourceSnapshot: snapshot,
			SourceSHA256: checksum, StagedFeatures: staging.Total(),
			ActiveFeatures: active, FeatureAreaLinks: links, Skipped: true,
			ProcessorVersion: ProcessorVersion,
		}
		if !snapshotDate.IsZero() {
			archive, err := archiveSnapshot(ctx, tx, sourceID, 0, snapshotDate, snapshot, checksum)
			if err != nil {
				return Report{}, err
			}
			report.ArchiveSnapshotID = archive.SnapshotID
			if err := tx.Commit(ctx); err != nil {
				return Report{}, fmt.Errorf("commit OSM archive for completed input: %w", err)
			}
		}
		return report, nil
	}

	if err := validateCurrentSnapshotAge(ctx, tx, snapshotDate); err != nil {
		return Report{}, err
	}
	otherProjections, err := previousBoundaryProjections(ctx, tx, boundarySetID)
	if err != nil {
		return Report{}, err
	}
	if err := deactivateMissing(ctx, tx); err != nil {
		return Report{}, err
	}
	if err := upsertFeatures(ctx, tx, runID, snapshot); err != nil {
		return Report{}, err
	}
	var archiveID int64
	if !snapshotDate.IsZero() {
		archive, err := archiveSnapshot(ctx, tx, sourceID, runID, snapshotDate, snapshot, checksum)
		if err != nil {
			return Report{}, err
		}
		archiveID = archive.SnapshotID
	}
	links, err := rebuildProjection(ctx, tx, runID, boundarySetID, levels)
	if err != nil {
		return Report{}, err
	}
	for _, p := range otherProjections {
		if _, err := rebuildProjection(ctx, tx, runID, p.boundarySetID, p.levels); err != nil {
			return Report{}, err
		}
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
	`, runID, active, links.Total())
	if err != nil {
		return Report{}, fmt.Errorf("complete OSM import: %w", err)
	}
	if command.RowsAffected() != 1 {
		return Report{}, errors.New("OSM import run was not in running state")
	}
	if err := tx.Commit(ctx); err != nil {
		return Report{}, fmt.Errorf("commit OSM import: %w", err)
	}
	return Report{
		ImportRunID: runID, SourceSnapshot: snapshot, SourceSHA256: checksum,
		StagedFeatures: staging.Total(), ActiveFeatures: active,
		FeatureAreaLinks: links.Total(), ProvinceLinks: links.Province,
		WardLinks: links.Ward, ProcessorVersion: ProcessorVersion, ArchiveSnapshotID: archiveID,
	}, nil
}

// RebuildLinks nâng cấp liên kết không gian cho snapshot đã import mà không cần
// đọc lại PBF hay staging. Đây là đường chạy phù hợp khi bổ sung cấp xã/phường.
func RebuildLinks(
	ctx context.Context,
	pool *pgxpool.Pool,
	boundarySetCode string,
	adminLevels []int16,
) (Report, error) {
	levels, err := normalizeAdminLevels(adminLevels)
	if err != nil {
		return Report{}, err
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return Report{}, fmt.Errorf("begin OSM link rebuild: %w", err)
	}
	defer tx.Rollback(context.Background())
	if err := lockWriter(ctx, tx); err != nil {
		return Report{}, err
	}

	boundarySetID, areaCounts, err := resolveBoundarySet(ctx, tx, boundarySetCode)
	if err != nil {
		return Report{}, err
	}
	for _, level := range levels {
		if areaCounts[level] == 0 {
			return Report{}, fmt.Errorf(
				"boundary set has no geometry for admin_level=%d",
				level,
			)
		}
	}

	report, err := currentCompletedRun(ctx, tx)
	if err != nil {
		return Report{}, err
	}

	links, err := rebuildProjection(ctx, tx, report.ImportRunID, boundarySetID, levels)
	if err != nil {
		return Report{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Report{}, fmt.Errorf("commit OSM link rebuild: %w", err)
	}
	report.FeatureAreaLinks = links.Total()
	report.ProvinceLinks = links.Province
	report.WardLinks = links.Ward
	report.RebuiltLinks = true
	return report, nil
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

func resolveBoundarySet(ctx context.Context, tx pgx.Tx, code string) (int64, map[int16]int, error) {
	if strings.TrimSpace(code) == "" {
		return 0, nil, errors.New("boundary set code is required")
	}
	var id int64
	err := tx.QueryRow(ctx, `SELECT id FROM gis.boundary_sets WHERE code=$1`, code).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil, fmt.Errorf("boundary set %q not found", code)
	}
	if err != nil {
		return 0, nil, fmt.Errorf("resolve boundary set: %w", err)
	}
	rows, err := tx.Query(ctx, `
		SELECT admin_level, count(*)
		FROM gis.admin_areas
		WHERE boundary_set_id=$1 AND geom IS NOT NULL
		GROUP BY admin_level
	`, id)
	if err != nil {
		return 0, nil, fmt.Errorf("count boundary targets: %w", err)
	}
	defer rows.Close()
	counts := map[int16]int{}
	for rows.Next() {
		var level int16
		var count int
		if err := rows.Scan(&level, &count); err != nil {
			return 0, nil, err
		}
		counts[level] = count
	}
	if err := rows.Err(); err != nil {
		return 0, nil, err
	}
	return id, counts, nil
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
		"feature_type_counts":       counts.ByFeatureType,
		"processor_version":         ProcessorVersion,
	})
	var id int64
	err := tx.QueryRow(ctx, `
		INSERT INTO gis.osm_import_runs(
			source_id,boundary_set_id,source_snapshot,source_path,
			source_sha256,processor_version,status,staged_feature_count,metadata
		)
		VALUES($1,$2,$3,$4,$5,$6,'running',$7,$8::jsonb)
		ON CONFLICT(
			source_id,boundary_set_id,source_sha256,processor_version
		) DO NOTHING
		RETURNING id
	`, sourceID, boundarySetID, snapshot, path, checksum, ProcessorVersion,
		counts.Total(), string(metadata)).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		err = tx.QueryRow(ctx, `
			SELECT id FROM gis.osm_import_runs
			WHERE source_id=$1 AND boundary_set_id=$2
			  AND source_sha256=$3 AND processor_version=$4
		`, sourceID, boundarySetID, checksum, ProcessorVersion).Scan(&id)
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
	FROM osm_stage.local_transport_lines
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

func rebuildAreaLinks(
	ctx context.Context,
	tx pgx.Tx,
	boundarySetID int64,
	adminLevels []int16,
) (LinkCounts, error) {
	wantProvince, wantWard := false, false
	for _, level := range adminLevels {
		wantProvince = wantProvince || level == 1
		wantWard = wantWard || level == 3
	}
	if _, err := tx.Exec(ctx, `
		DELETE FROM gis.osm_feature_admin_areas WHERE boundary_set_id=$1
	`, boundarySetID); err != nil {
		return LinkCounts{}, fmt.Errorf("clear OSM area links: %w", err)
	}

	// Liên kết cấp tỉnh luôn được tạo tạm khi cần cấp xã để giới hạn mỗi feature
	// vào các xã thuộc đúng tỉnh cha, tránh so sánh toàn bộ feature × 3.321 xã.
	provinceCommand, err := tx.Exec(ctx, `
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
		return LinkCounts{}, fmt.Errorf("build OSM province links: %w", err)
	}
	counts := LinkCounts{Province: provinceCommand.RowsAffected()}

	if wantWard {
		wardCommand, err := tx.Exec(ctx, `
			WITH RECURSIVE ancestors AS (
			    SELECT ward.id AS ward_id, parent.id AS ancestor_id, parent.parent_id, parent.admin_level
			    FROM gis.admin_areas ward
			    JOIN gis.admin_areas parent
			      ON parent.id=ward.parent_id AND parent.boundary_set_id=ward.boundary_set_id
			     AND parent.admin_level<ward.admin_level
			    WHERE ward.boundary_set_id=$1 AND ward.admin_level=3 AND ward.geom IS NOT NULL
			    UNION ALL
			    SELECT child.ward_id, parent.id, parent.parent_id, parent.admin_level
			    FROM ancestors child
			    JOIN gis.admin_areas parent ON parent.id=child.parent_id AND parent.boundary_set_id=$1
			     AND parent.admin_level<child.admin_level
			    WHERE child.admin_level>1
			), ward_provinces AS (
			    SELECT ward_id, ancestor_id AS province_id FROM ancestors WHERE admin_level=1
			)
			INSERT INTO gis.osm_feature_admin_areas(
				feature_id,admin_area_id,boundary_set_id,
				intersection_length_km,intersection_area_km2
			)
			SELECT
				feature.id, ward.id, ward.boundary_set_id,
				CASE WHEN ST_Dimension(feature.geom)=1 THEN
					ST_Length(
						ST_CollectionExtract(intersection.geom,2)::geography
					)/1000
				END,
				CASE WHEN ST_Dimension(feature.geom)=2 THEN
					ST_Area(
						ST_CollectionExtract(intersection.geom,3)::geography
					)/1000000
				END
			FROM gis.osm_feature_admin_areas AS province_link
			JOIN gis.admin_areas AS province
			  ON province.id=province_link.admin_area_id
			 AND province.boundary_set_id=province_link.boundary_set_id
			 AND province.admin_level=1
			JOIN gis.osm_features AS feature
			  ON feature.id=province_link.feature_id
			 AND feature.is_active
			JOIN ward_provinces relation ON relation.province_id=province.id
			JOIN gis.admin_areas AS ward
			  ON ward.id=relation.ward_id
			 AND ward.boundary_set_id=province.boundary_set_id
			 AND ward.admin_level=3
			 AND ward.geom IS NOT NULL
			 AND feature.geom && ward.geom
			 AND ST_Intersects(feature.geom,ward.geom)
			CROSS JOIN LATERAL (
				SELECT ST_Intersection(feature.geom,ward.geom) AS geom
			) AS intersection
			WHERE province_link.boundary_set_id=$1
			  AND (
				(ST_Dimension(feature.geom)=0 AND
				 ST_Covers(ward.geom,feature.geom))
				OR (ST_Dimension(feature.geom)=1 AND
				    NOT ST_IsEmpty(ST_CollectionExtract(intersection.geom,2)))
				OR (ST_Dimension(feature.geom)=2 AND
				    NOT ST_IsEmpty(ST_CollectionExtract(intersection.geom,3)))
			  )
			ON CONFLICT(feature_id,admin_area_id) DO UPDATE SET
				boundary_set_id=EXCLUDED.boundary_set_id,
				intersection_length_km=EXCLUDED.intersection_length_km,
				intersection_area_km2=EXCLUDED.intersection_area_km2
		`, boundarySetID)
		if err != nil {
			return LinkCounts{}, fmt.Errorf("build OSM ward links: %w", err)
		}
		counts.Ward = wardCommand.RowsAffected()
	}

	if !wantProvince {
		command, err := tx.Exec(ctx, `
			DELETE FROM gis.osm_feature_admin_areas AS membership
			USING gis.admin_areas AS area
			WHERE membership.admin_area_id=area.id
			  AND membership.boundary_set_id=$1
			  AND area.admin_level=1
		`, boundarySetID)
		if err != nil {
			return LinkCounts{}, fmt.Errorf("remove temporary OSM province links: %w", err)
		}
		counts.Province -= command.RowsAffected()
	}
	return counts, nil
}

func normalizeAdminLevels(levels []int16) ([]int16, error) {
	if len(levels) == 0 {
		return []int16{1, 3}, nil
	}
	seen := map[int16]bool{}
	result := make([]int16, 0, len(levels))
	for _, level := range levels {
		if level != 1 && level != 3 {
			return nil, fmt.Errorf(
				"unsupported OSM admin level %d; supported levels are 1 and 3",
				level,
			)
		}
		if !seen[level] {
			seen[level] = true
			result = append(result, level)
		}
	}
	return result, nil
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
