WITH ranked_runs AS (
    SELECT
        id,
        min(id) OVER (
            PARTITION BY source_id, boundary_set_id, source_sha256
        ) AS keeper_id
    FROM gis.osm_import_runs
), duplicate_runs AS (
    SELECT id, keeper_id
    FROM ranked_runs
    WHERE id <> keeper_id
)
UPDATE gis.osm_features AS feature
SET current_import_run_id = duplicate.keeper_id
FROM duplicate_runs AS duplicate
WHERE feature.current_import_run_id = duplicate.id;

WITH ranked_runs AS (
    SELECT
        id,
        row_number() OVER (
            PARTITION BY source_id, boundary_set_id, source_sha256
            ORDER BY id
        ) AS position
    FROM gis.osm_import_runs
)
DELETE FROM gis.osm_import_runs AS run
USING ranked_runs AS ranked
WHERE run.id = ranked.id
  AND ranked.position > 1;

ALTER TABLE gis.osm_import_runs
    DROP CONSTRAINT osm_import_runs_snapshot_processor_unique,
    DROP CONSTRAINT osm_import_runs_processor_version_not_blank,
    DROP COLUMN processor_version;

ALTER TABLE gis.osm_import_runs
    ADD CONSTRAINT osm_import_runs_snapshot_unique
        UNIQUE (source_id, boundary_set_id, source_sha256);
