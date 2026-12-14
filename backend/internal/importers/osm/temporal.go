package osm

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const writerLockID = int64(0x4f534d)

func lockWriter(ctx context.Context, tx pgx.Tx) error {
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", writerLockID); err != nil {
		return fmt.Errorf("lock OSM writer: %w", err)
	}
	return nil
}

func parseSnapshotDate(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, nil
	}
	d, err := time.Parse(time.DateOnly, raw)
	if err != nil || d.Year() < 2004 || d.Year() > 2200 {
		return time.Time{}, errors.New("snapshot date must be a valid source date (YYYY-MM-DD, year 2004–2200)")
	}
	return d, nil
}

type ArchiveReport struct {
	SnapshotID int64
	ObservedOn string
	Features int64
	Skipped bool
}

// Archive imports dated staging without modifying current feature or link tables.
func Archive(ctx context.Context, pool *pgxpool.Pool, options Options) (ArchiveReport, error) {
	date, err := parseSnapshotDate(options.SnapshotDate)
	if err != nil {
		return ArchiveReport{}, err
	}
	if date.IsZero() {
		return ArchiveReport{}, errors.New("archive-only requires the verified source --snapshot-date")
	}
	snapshot, checksum, err := ValidateInput(options)
	if err != nil {
		return ArchiveReport{}, err
	}
	if _, err := InspectStaging(ctx, pool); err != nil {
		return ArchiveReport{}, err
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return ArchiveReport{}, fmt.Errorf("begin OSM archive: %w", err)
	}
	defer tx.Rollback(context.Background())
	if err := lockWriter(ctx, tx); err != nil {
		return ArchiveReport{}, err
	}
	sourceID, err := upsertSource(ctx, tx)
	if err != nil {
		return ArchiveReport{}, err
	}
	out, err := archiveSnapshot(ctx, tx, sourceID, 0, date, snapshot, checksum)
	if err != nil {
		return ArchiveReport{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ArchiveReport{}, fmt.Errorf("commit OSM archive: %w", err)
	}
	return out, nil
}

func archiveSnapshot(ctx context.Context, tx pgx.Tx, sourceID, currentRunID int64, date time.Time, snapshot, checksum string) (ArchiveReport, error) {
	observedOn := date.Format(time.DateOnly)
	out := ArchiveReport{ObservedOn:observedOn}
	err := tx.QueryRow(ctx, `
		INSERT INTO gis.osm_snapshots(source_id,source_snapshot,source_sha256,processor_version,observed_on)
		VALUES($1,$2,$3,$4,$5::date)
		ON CONFLICT (source_id,source_sha256,processor_version) DO NOTHING
		RETURNING id
	`,sourceID,snapshot,checksum,ProcessorVersion,date).Scan(&out.SnapshotID)
	if errors.Is(err,pgx.ErrNoRows){
		var existingDate string
		err = tx.QueryRow(ctx,`
			SELECT id,to_char(observed_on,'YYYY-MM-DD'),feature_count
			FROM gis.osm_snapshots WHERE source_id=$1 AND source_sha256=$2 AND processor_version=$3
		`,sourceID,checksum,ProcessorVersion).Scan(&out.SnapshotID,&existingDate,&out.Features)
		if err!=nil {return ArchiveReport{},fmt.Errorf("read existing OSM archive: %w",err)}
		if existingDate!=observedOn||out.Features<=0 {
			return ArchiveReport{},fmt.Errorf("OSM archive for this checksum already has date %s or is incomplete",existingDate)
		}
		out.Skipped=true
		return out,nil
	}
	if err!=nil {return ArchiveReport{},fmt.Errorf("create OSM archive metadata: %w",err)}
	var count int64
	if currentRunID>0 {
		cmd, err:=tx.Exec(ctx,`
			INSERT INTO gis.osm_snapshot_features(snapshot_id,osm_type,osm_id,feature_type,subtype,name,tags,geom)
			SELECT $1,osm_type,osm_id,feature_type,subtype,name,tags,geom
			FROM gis.osm_features WHERE current_import_run_id=$2 AND is_active
		`,out.SnapshotID,currentRunID)
		if err!=nil {return ArchiveReport{},fmt.Errorf("copy current OSM snapshot to archive: %w",err)}
		count=cmd.RowsAffected()
	} else {
		query:=`
			WITH staged AS (`+stagedFeaturesSQL+`)
			INSERT INTO gis.osm_snapshot_features(snapshot_id,osm_type,osm_id,feature_type,subtype,name,tags,geom)
			SELECT $1,osm_type,osm_id,feature_type,NULLIF(btrim(subtype),''),NULLIF(btrim(name),''),tags,ST_Force2D(geom)
			FROM staged WHERE geom IS NOT NULL AND NOT ST_IsEmpty(geom) AND ST_IsValid(geom)
		`
		cmd,err:=tx.Exec(ctx,query,out.SnapshotID)
		if err!=nil {return ArchiveReport{},fmt.Errorf("write dated OSM archive from staging: %w",err)}
		count=cmd.RowsAffected()
	}
	if count==0{return ArchiveReport{},errors.New("OSM archive has no valid features")}
	if _,err:=tx.Exec(ctx,"UPDATE gis.osm_snapshots SET feature_count=$2 WHERE id=$1 AND feature_count=0",out.SnapshotID,count);err!=nil{
		return ArchiveReport{},fmt.Errorf("finalize OSM archive: %w",err)
	}
	out.Features=count
	return out,nil
}

func currentCompletedRun(ctx context.Context, tx pgx.Tx) (Report, error) {
	var report Report
	err:=tx.QueryRow(ctx,`
		SELECT r.id,r.source_snapshot,r.source_sha256,COALESCE(r.staged_feature_count,0),active.n,r.processor_version
		FROM (
		    SELECT min(current_import_run_id) AS min_id,max(current_import_run_id) AS max_id,count(*)::bigint AS n
		    FROM gis.osm_features WHERE is_active
		) active JOIN gis.osm_import_runs r ON r.id=active.min_id AND active.min_id=active.max_id
		WHERE r.status='completed'
	`).Scan(&report.ImportRunID,&report.SourceSnapshot,&report.SourceSHA256,&report.StagedFeatures,&report.ActiveFeatures,&report.ProcessorVersion)
	if errors.Is(err,pgx.ErrNoRows){
		return Report{},errors.New("no single completed OSM snapshot backs the active features; import a verified current extract first")
	}
	if err!=nil{return Report{},fmt.Errorf("read the live OSM snapshot: %w",err)}
	return report,nil
}

func validateCurrentSnapshotAge(ctx context.Context, tx pgx.Tx, observed time.Time) error {
	if observed.IsZero(){return nil}
	var latest string
	err:=tx.QueryRow(ctx,`
		SELECT to_char(s.observed_on,'YYYY-MM-DD') FROM gis.osm_features f
		JOIN gis.osm_import_runs r ON r.id=f.current_import_run_id AND r.status='completed'
		JOIN gis.osm_snapshots s ON s.source_id=r.source_id AND s.source_sha256=r.source_sha256
		  AND s.processor_version=r.processor_version AND s.feature_count>0
		WHERE f.is_active ORDER BY s.observed_on DESC LIMIT 1
	`).Scan(&latest)
	if errors.Is(err,pgx.ErrNoRows){return nil}
	if err!=nil{return fmt.Errorf("verify OSM snapshot age: %w",err)}
	if observed.Format(time.DateOnly)<latest{
		return fmt.Errorf("dated extract is older than active OSM snapshot %s; use --archive-only",latest)
	}
	return nil
}

type boundaryProjection struct {
	boundarySetID int64
	levels []int16
}

// Include projections built before link manifests were introduced. The next
// import refreshes the same boundary sets instead of keeping stale intersections
// for features whose geometry changed.
func previousBoundaryProjections(ctx context.Context, tx pgx.Tx, primaryID int64) ([]boundaryProjection,error){
	rows,err:=tx.Query(ctx,`
		WITH existing AS (
			SELECT m.boundary_set_id, array_agg(DISTINCT a.admin_level ORDER BY a.admin_level) AS levels
			FROM gis.osm_feature_admin_areas m
			JOIN gis.admin_areas a ON a.id=m.admin_area_id AND a.boundary_set_id=m.boundary_set_id
			WHERE a.admin_level IN (1,3) AND m.boundary_set_id<>$1
			GROUP BY m.boundary_set_id
		)
		SELECT COALESCE(existing.boundary_set_id,tracked.boundary_set_id),
		       COALESCE(tracked.linked_admin_levels,existing.levels)
		FROM existing FULL JOIN gis.osm_current_boundary_links tracked USING(boundary_set_id)
		WHERE COALESCE(existing.boundary_set_id,tracked.boundary_set_id)<>$1
		ORDER BY 1
	`,primaryID)
	if err!=nil{return nil,fmt.Errorf("load OSM boundary projections: %w",err)}
	defer rows.Close()
	var plans []boundaryProjection
	for rows.Next(){
		var p boundaryProjection
		if err:=rows.Scan(&p.boundarySetID,&p.levels);err!=nil{return nil,fmt.Errorf("read OSM boundary projection: %w",err)}
		plans=append(plans,p)
	}
	if err:=rows.Err();err!=nil{return nil,err}
	return plans,nil
}

func rebuildProjection(ctx context.Context, tx pgx.Tx, runID,boundaryID int64, levels []int16) (LinkCounts,error) {
	counts,err:=rebuildAreaLinks(ctx,tx,boundaryID,levels)
	if err!=nil{return LinkCounts{},fmt.Errorf("build OSM projection %s: %w",strconv.FormatInt(boundaryID,10),err)}
	if _,err:=tx.Exec(ctx,`
		INSERT INTO gis.osm_current_boundary_links(boundary_set_id,import_run_id,linked_admin_levels,province_link_count,ward_link_count)
		VALUES($1,$2,$3::smallint[],$4,$5)
		ON CONFLICT (boundary_set_id) DO UPDATE SET
			import_run_id=EXCLUDED.import_run_id, linked_admin_levels=EXCLUDED.linked_admin_levels,
			province_link_count=EXCLUDED.province_link_count, ward_link_count=EXCLUDED.ward_link_count, rebuilt_at=now()
	`,boundaryID,runID,levels,counts.Province,counts.Ward);err!=nil{return LinkCounts{},fmt.Errorf("record OSM link projection provenance: %w",err)}
	return counts,nil
}