-- name: CountPlanningWards :one
SELECT count(*)::bigint
FROM gis.admin_areas w
JOIN gis.admin_areas p ON p.id = w.parent_id
    AND p.boundary_set_id = w.boundary_set_id
JOIN gis.boundary_sets b ON b.id = w.boundary_set_id
WHERE b.code = 'vn_admin_2025_34'
    AND p.code = '48' AND p.admin_level = 1
    AND w.admin_level = 3;

-- name: CreatePlanningRun :one
WITH input AS (
    SELECT sqlc.arg(request_json)::text::jsonb AS j
)
INSERT INTO planning.import_runs (
    layer_id, manifest_sha256, source_url,
    captured_at, expected_count, metadata
)
SELECT (j->>'layer_id')::smallint,
       j->>'manifest_sha256', j->>'source_url',
       (j->>'captured_at')::timestamptz,
       (j->>'expected_count')::bigint,
       j->'metadata'
FROM input
ON CONFLICT (layer_id, manifest_sha256) DO NOTHING
RETURNING id;

-- name: InsertPlanningBatch :execrows
WITH input AS (
    SELECT sqlc.arg(request_json)::text::jsonb AS j
), items AS (
    SELECT (j->>'run_id')::bigint AS run_id,
           jsonb_array_elements(j->'rows')::jsonb AS item
    FROM input
), rows AS (
    SELECT run_id,
           (item->>'object_id')::bigint AS object_id,
           (item->'properties')::jsonb AS properties,
           (item->'raw_geometry')::jsonb AS raw_geometry,
           (item->>'geometry_issue')::text AS geometry_issue,
           (item->>'source_file')::text AS source_file
    FROM items
), parsed AS MATERIALIZED (
    SELECT rows.run_id, rows.object_id, rows.properties,
        rows.raw_geometry, rows.geometry_issue, rows.source_file,
        CASE WHEN geometry_issue <> '' OR raw_geometry IS NULL
                  OR raw_geometry = 'null'::jsonb
             THEN NULL
             ELSE ST_Force2D(ST_SetSRID(
                  ST_GeomFromGeoJSON(raw_geometry::text), 4326))
        END AS g
    FROM rows
), classified AS MATERIALIZED (
    SELECT parsed.run_id, parsed.object_id, parsed.properties,
        parsed.raw_geometry, parsed.geometry_issue, parsed.source_file, parsed.g,
        CASE WHEN g IS NULL THEN 'missing'
             WHEN ST_IsEmpty(g) OR NOT ST_IsValid(g) THEN 'invalid'
             ELSE 'valid'
        END AS state
    FROM parsed
)
INSERT INTO planning.features (
    run_id, object_id, properties, raw_geometry,
    geom, geometry_status, geometry_issue, source_file
)
SELECT run_id, object_id, properties, raw_geometry,
    CASE WHEN state = 'valid' THEN g ELSE NULL END,
    state,
    CASE WHEN state = 'invalid' THEN ST_IsValidReason(g)
         WHEN state = 'missing' THEN coalesce(nullif(geometry_issue, ''), 'Missing geometry')
         ELSE NULL END,
    source_file
FROM classified;

-- name: LinkPlanningRunToWards :execrows
INSERT INTO planning.feature_admin_areas (
    feature_id, boundary_set_id, admin_area_id
)
SELECT f.id, w.boundary_set_id, w.id
FROM planning.features f
JOIN gis.admin_areas w
    ON w.admin_level = 3
    AND w.geom && f.geom
    AND ST_Intersects(w.geom, f.geom)
JOIN gis.admin_areas p ON p.id = w.parent_id
    AND p.boundary_set_id = w.boundary_set_id
JOIN gis.boundary_sets b ON b.id = w.boundary_set_id
WHERE f.run_id = sqlc.arg(run_id)::bigint
    AND f.geometry_status = 'valid'
    AND b.code = 'vn_admin_2025_34'
    AND p.code = '48' AND p.admin_level = 1
ON CONFLICT DO NOTHING;

-- name: GetPlanningRunStats :one
SELECT count(*)::bigint AS total,
       count(*) FILTER (WHERE geometry_status = 'valid')::bigint AS valid,
       count(*) FILTER (WHERE geometry_status = 'missing')::bigint AS missing,
       count(*) FILTER (WHERE geometry_status = 'invalid')::bigint AS invalid
FROM planning.features
WHERE run_id = sqlc.arg(run_id)::bigint;