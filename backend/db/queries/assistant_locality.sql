-- name: GetAssistantLocalityBoundary :one
SELECT b.id AS boundary_set_id, b.code AS boundary_code, b.name AS boundary_name,
       b.source_name, COALESCE(b.source_url, '')::text AS source_url,
       CASE WHEN a.area_km2 > 0 THEN a.area_km2::double precision
            ELSE ST_Area(a.geom::geography) / 1000000.0
       END::double precision AS area_km2,
       CASE WHEN a.area_km2 > 0 THEN COALESCE(a.area_method, 'postgis_geography')
            ELSE 'postgis_geography'
       END::text AS area_method
FROM gis.admin_areas a
JOIN gis.boundary_sets b ON b.id = a.boundary_set_id
WHERE a.id = sqlc.arg(area_id)::bigint AND a.admin_level IN (1, 3)
  AND (sqlc.arg(boundary_code)::text = '' OR b.code = sqlc.arg(boundary_code)::text);

-- name: ListAssistantLocalityNeighbors :many
WITH RECURSIVE focus AS (
    SELECT a.id, a.geom, a.admin_level, a.boundary_set_id
    FROM gis.admin_areas a
    JOIN gis.boundary_sets b ON b.id = a.boundary_set_id
    WHERE a.id = sqlc.arg(area_id)::bigint AND a.admin_level IN (1, 3)
      AND (sqlc.arg(boundary_code)::text = '' OR b.code = sqlc.arg(boundary_code)::text)
), neighbors AS (
    SELECT a.id, a.code, a.name, a.admin_level, a.admin_type, a.source_properties,
           a.parent_id, a.boundary_set_id
    FROM focus f
    JOIN gis.admin_areas a ON a.boundary_set_id = f.boundary_set_id
        AND a.admin_level = f.admin_level AND a.id <> f.id AND a.geom && f.geom
    -- For polygons the matrix requires a shared boundary line, not a point or overlap.
    WHERE ST_Relate(f.geom, a.geom, 'FF*F1****')
), ancestors AS (
    SELECT n.id AS neighbor_id, p.id, p.name, p.parent_id, p.admin_level, p.boundary_set_id
    FROM neighbors n
    JOIN gis.admin_areas p ON p.id = n.parent_id AND p.boundary_set_id = n.boundary_set_id
    WHERE n.admin_level = 3 AND p.admin_level < n.admin_level
    UNION ALL
    SELECT c.neighbor_id, p.id, p.name, p.parent_id, p.admin_level, p.boundary_set_id
    FROM ancestors c
    JOIN gis.admin_areas p ON p.id = c.parent_id AND p.boundary_set_id = c.boundary_set_id
    WHERE c.admin_level > 1 AND p.admin_level < c.admin_level
)
SELECT n.id, n.code, n.name,
       COALESCE(NULLIF(n.source_properties->>'fullName', ''), n.name)::text AS full_name,
       n.admin_level, n.admin_type,
       COALESCE(p.id, 0)::bigint AS parent_id,
       COALESCE(p.name, '')::text AS parent_name
FROM neighbors n
LEFT JOIN ancestors p ON p.neighbor_id = n.id AND p.admin_level = 1
ORDER BY n.name, n.id;