-- name: GetGeographyBoundaryCoverage :one
SELECT count(*)::bigint AS area_count,
       count(*) FILTER (WHERE a.geom IS NOT NULL AND NOT ST_IsEmpty(a.geom))::bigint AS polygon_count,
       count(*) FILTER (WHERE EXISTS (
           SELECT 1 FROM gis.osm_feature_admin_areas l JOIN gis.osm_features f ON f.id = l.feature_id
           WHERE l.boundary_set_id = a.boundary_set_id AND l.admin_area_id = a.id AND f.is_active
       ))::bigint AS osm_linked_area_count
FROM gis.admin_areas a
WHERE a.boundary_set_id = sqlc.arg(boundary_set_id)::bigint
  AND a.admin_level = sqlc.arg(admin_level)::smallint;

-- name: GetTemporalBoundaryCode :one
SELECT code FROM gis.boundary_sets WHERE id=sqlc.arg(boundary_set_id)::bigint;
