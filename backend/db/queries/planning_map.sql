-- name: GetPlanningMapArea :one
SELECT a.id
FROM gis.admin_areas a
JOIN gis.boundary_sets b ON b.id = a.boundary_set_id
LEFT JOIN gis.admin_areas p ON p.id = a.parent_id AND p.boundary_set_id = a.boundary_set_id
WHERE a.id = sqlc.arg(area_id)::bigint
  AND b.code = 'vn_admin_2025_34'
  AND a.geom IS NOT NULL
  AND ((a.admin_level = 1 AND a.code = '48')
       OR (a.admin_level = 3 AND p.admin_level = 1 AND p.code = '48'));

-- name: ListPlanningMapLayers :many
SELECT jsonb_build_object(
    'layer_id', l.id, 'kind', l.kind, 'run_id', r.id,
    'captured_at', r.captured_at, 'source_url', r.source_url,
    'expected_count', r.expected_count,
    'name', r.metadata->>'name',
    'renderer', r.metadata #> '{drawingInfo,renderer}',
    'fields', r.metadata->'fields'
)::text AS payload
FROM planning.layers l
JOIN planning.import_runs r ON r.id = (
    SELECT r2.id FROM planning.import_runs r2
    WHERE r2.layer_id = l.id
    ORDER BY r2.captured_at DESC, r2.id DESC LIMIT 1
)
ORDER BY l.id;

-- name: GetPlanningMapRunLayer :one
SELECT layer_id FROM planning.import_runs WHERE id = sqlc.arg(run_id)::bigint;

-- name: ListPlanningMapFeatures :many
WITH viewport AS (
    SELECT ST_MakeEnvelope(sqlc.arg(min_lng)::double precision,
        sqlc.arg(min_lat)::double precision, sqlc.arg(max_lng)::double precision,
        sqlc.arg(max_lat)::double precision, 4326) AS geom
), scope AS MATERIALIZED (
    SELECT ST_Intersection(a.geom, viewport.geom) AS geom
    FROM gis.admin_areas a CROSS JOIN viewport
    WHERE a.id = sqlc.arg(area_id)::bigint
)
SELECT jsonb_build_object(
    'type', 'Feature', 'id', f.id,
    'geometry', ST_AsGeoJSON(ST_SimplifyPreserveTopology(
        f.geom, sqlc.arg(tolerance)::double precision), 7)::jsonb,
    'properties', jsonb_build_object(
        'object_id', f.object_id,
        'category', COALESCE(f.properties->>(r.metadata #>> '{drawingInfo,renderer,field1}'), '')
    )
)::text AS payload
FROM planning.features f
JOIN planning.import_runs r ON r.id = f.run_id
CROSS JOIN scope
WHERE f.run_id = sqlc.arg(run_id)::bigint
  AND f.geometry_status = 'valid'
  AND f.geom && scope.geom
  AND ST_Intersects(f.geom, scope.geom)
ORDER BY f.id
LIMIT sqlc.arg(result_limit)::integer;

-- name: GetPlanningMapFeature :one
SELECT jsonb_build_object(
    'id', f.id, 'object_id', f.object_id,
    'layer_id', r.layer_id, 'run_id', r.id,
    'captured_at', r.captured_at, 'source_url', r.source_url,
    'properties', f.properties - 'Shape' - 'SHAPE' - 'shape'
)::text AS payload
FROM planning.features f
JOIN planning.import_runs r ON r.id = f.run_id
JOIN gis.admin_areas a ON a.id = sqlc.arg(area_id)::bigint
WHERE f.id = sqlc.arg(feature_id)::bigint
  AND f.run_id = sqlc.arg(run_id)::bigint
  AND f.geometry_status = 'valid'
  AND f.geom && a.geom
  AND ST_Intersects(f.geom, a.geom);
