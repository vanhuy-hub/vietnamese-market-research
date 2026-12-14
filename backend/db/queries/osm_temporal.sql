-- name: ListOSMArchiveSnapshots :many
SELECT id, source_snapshot, observed_on, source_sha256, processor_version, feature_count
FROM gis.osm_snapshots
WHERE feature_count > 0
ORDER BY observed_on DESC,id DESC
LIMIT sqlc.arg(result_limit)::integer;

-- name: ResolveOSMArchiveSnapshot :one
SELECT id, source_snapshot, observed_on, source_sha256, processor_version, feature_count
FROM gis.osm_snapshots
WHERE observed_on <= sqlc.arg(data_as_of)::date AND feature_count > 0
ORDER BY observed_on DESC,id DESC LIMIT 1;

-- name: GetOSMCurrentBoundaryProjection :one
SELECT link.boundary_set_id, link.linked_admin_levels, link.rebuilt_at,
       link.province_link_count, link.ward_link_count, r.id AS import_run_id, r.source_snapshot,
       s.observed_on
FROM gis.osm_current_boundary_links link
JOIN gis.osm_import_runs r ON r.id=link.import_run_id AND r.status='completed'
LEFT JOIN gis.osm_snapshots s ON s.source_id=r.source_id AND s.source_sha256=r.source_sha256
    AND s.processor_version=r.processor_version AND s.feature_count>0
WHERE link.boundary_set_id=sqlc.arg(boundary_set_id)::bigint;

-- name: ListOSMArchiveFeaturesInArea :many
WITH rules AS (
    SELECT (rule_item ->> 'stored_type')::text AS stored_type,
           (rule_item ->> 'subtype')::text AS subtype,
           (rule_item ->> 'canonical')::text AS canonical
    FROM jsonb_array_elements(sqlc.arg(osm_type_rules)::jsonb) AS rule_item
), area AS (
    SELECT a.geom FROM gis.admin_areas a
    WHERE a.id=sqlc.arg(area_id)::bigint AND a.boundary_set_id=sqlc.arg(boundary_set_id)::bigint
      AND a.admin_level IN (1,3)
), matched AS MATERIALIZED (
    SELECT f.osm_type::text AS osm_type,f.osm_id,
      COALESCE(r.canonical,f.feature_type)::text AS feature_type,
      COALESCE(f.subtype,'')::text AS subtype,
      COALESCE(f.name,'')::text AS name,
      CASE WHEN ST_Dimension(f.geom)=0 THEN f.geom
           ELSE ST_CollectionExtract(ST_Intersection(f.geom,a.geom),(ST_Dimension(f.geom)+1)::integer) END AS clipped
    FROM area a
    JOIN gis.osm_snapshot_features f ON f.snapshot_id=sqlc.arg(snapshot_id)::bigint AND f.geom && a.geom
      AND ST_Intersects(f.geom,a.geom)
    LEFT JOIN rules r ON r.stored_type=f.feature_type AND r.subtype=f.subtype
    WHERE COALESCE(r.canonical,f.feature_type)=ANY(sqlc.arg(feature_types)::text[])
      AND (ST_Dimension(f.geom)<>0 OR ST_Covers(a.geom,f.geom))
)
SELECT osm_type,osm_id,feature_type,subtype,name,ST_AsGeoJSON(clipped,6)::text AS geometry_json
FROM matched
WHERE NOT ST_IsEmpty(clipped)
ORDER BY feature_type,osm_type,osm_id
LIMIT sqlc.arg(result_limit)::integer OFFSET sqlc.arg(page_offset)::integer;

-- name: GetOSMArchiveSnapshot :one
SELECT id, source_snapshot, observed_on
FROM gis.osm_snapshots
WHERE id = sqlc.arg(snapshot_id)::bigint AND feature_count > 0;

-- name: HistoricalOSMAreaHasPolygon :one
SELECT EXISTS (
    SELECT 1 FROM gis.admin_areas
    WHERE id = sqlc.arg(area_id)::bigint AND boundary_set_id = sqlc.arg(boundary_set_id)::bigint
      AND admin_level IN (1, 3) AND geom IS NOT NULL AND NOT ST_IsEmpty(geom)
)::boolean AS has_polygon;
