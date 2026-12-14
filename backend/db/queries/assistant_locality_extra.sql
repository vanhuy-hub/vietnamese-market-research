-- name: GetAssistantLocalityAdminFields :one
SELECT COALESCE(NULLIF(a.source_properties->>'postalCode', ''), '')::text AS postal_code,
       COALESCE(NULLIF(a.source_properties->>'postalCodePrefix', ''), '')::text AS postal_prefix,
       (a.geom IS NOT NULL AND NOT ST_IsEmpty(a.geom))::boolean AS has_point,
       COALESCE(ST_X(ST_PointOnSurface(a.geom)), 0)::double precision AS longitude,
       COALESCE(ST_Y(ST_PointOnSurface(a.geom)), 0)::double precision AS latitude
FROM gis.admin_areas a
JOIN gis.boundary_sets b ON b.id = a.boundary_set_id
WHERE a.id = sqlc.arg(area_id)::bigint AND a.admin_level IN (1, 3)
  AND (sqlc.arg(boundary_code)::text = '' OR b.code = sqlc.arg(boundary_code)::text);

-- name: GetAssistantLocalityChildCounts :one
WITH RECURSIVE focus AS (
    SELECT a.id, a.boundary_set_id
    FROM gis.admin_areas a
    JOIN gis.boundary_sets b ON b.id = a.boundary_set_id
    WHERE a.id = sqlc.arg(area_id)::bigint AND a.admin_level = 1
      AND (sqlc.arg(boundary_code)::text = '' OR b.code = sqlc.arg(boundary_code)::text)
), descendants AS (
    SELECT c.id, c.admin_level, c.admin_type, c.boundary_set_id
    FROM focus f JOIN gis.admin_areas c ON c.parent_id = f.id AND c.boundary_set_id = f.boundary_set_id
    WHERE c.admin_level IN (2, 3)
    UNION ALL
    SELECT c.id, c.admin_level, c.admin_type, c.boundary_set_id
    FROM descendants p JOIN gis.admin_areas c ON c.parent_id = p.id AND c.boundary_set_id = p.boundary_set_id
    WHERE p.admin_level = 2 AND c.admin_level = 3
)
SELECT count(*) FILTER (WHERE admin_type = 'commune')::bigint AS communes,
       count(*) FILTER (WHERE admin_type = 'ward')::bigint AS wards,
       count(*) FILTER (WHERE admin_type = 'township')::bigint AS townships,
       count(*) FILTER (WHERE admin_type = 'special_zone')::bigint AS special_zones,
       count(*)::bigint AS total
FROM descendants WHERE admin_level = 3;

-- name: ListAssistantLocalityCrosswalk :many
WITH targets AS (
    SELECT DISTINCT e.crosswalk_set_id, e.target_admin_area_id
    FROM gis.admin_area_crosswalk_entries e
    JOIN gis.admin_area_crosswalk_sets s ON s.id = e.crosswalk_set_id
    WHERE (e.source_admin_area_id = sqlc.arg(area_id)::bigint OR e.target_admin_area_id = sqlc.arg(area_id)::bigint)
      AND s.code = 'vn_admin_pre_2025_63_to_2025_34'
)
SELECT source.code AS source_code, source.name AS source_name, source_set.code AS source_boundary,
       target.code AS target_code, target.name AS target_name, target_set.code AS target_boundary,
       e.relation_type,
       to_char(c.effective_from, 'YYYY-MM-DD')::text AS conversion_effective_from,
       coalesce(c.legal_basis->0->>'document_number', '')::text AS basis_number,
       coalesce(c.legal_basis->0->>'title', '')::text AS basis_title,
       coalesce(c.legal_basis->0->>'url', '')::text AS basis_url
FROM targets t
JOIN gis.admin_area_crosswalk_sets c ON c.id = t.crosswalk_set_id
JOIN gis.admin_area_crosswalk_entries e ON e.crosswalk_set_id = t.crosswalk_set_id
   AND e.target_admin_area_id = t.target_admin_area_id
JOIN gis.admin_areas source ON source.id = e.source_admin_area_id AND source.boundary_set_id = e.source_boundary_set_id
JOIN gis.admin_areas target ON target.id = e.target_admin_area_id AND target.boundary_set_id = e.target_boundary_set_id
JOIN gis.boundary_sets source_set ON source_set.id = source.boundary_set_id
JOIN gis.boundary_sets target_set ON target_set.id = target.boundary_set_id
WHERE source.admin_level = target.admin_level
ORDER BY target.code, source.code
LIMIT 51;

-- name: GetAssistantAdjacentAreaRank :one
WITH focus AS (
    SELECT a.id, a.admin_level, a.boundary_set_id, a.geom
    FROM gis.admin_areas a JOIN gis.boundary_sets b ON b.id = a.boundary_set_id
    WHERE a.id = sqlc.arg(area_id)::bigint AND a.admin_level IN (1,3)
      AND (sqlc.arg(boundary_code)::text = '' OR b.code = sqlc.arg(boundary_code)::text)
), cohort AS (
    SELECT a.id, a.area_km2
    FROM focus f
    JOIN gis.admin_areas a ON a.boundary_set_id = f.boundary_set_id AND a.admin_level = f.admin_level
     AND (a.id = f.id OR (a.geom && f.geom AND ST_Relate(f.geom, a.geom, 'FF*F1****')))
), ranked AS (
    SELECT id, area_km2,
           rank() OVER (ORDER BY area_km2 DESC)::bigint AS position,
           count(*) OVER ()::bigint AS measured
    FROM cohort WHERE area_km2 > 0
)
SELECT r.area_km2::double precision, r.position, r.measured,
       (SELECT count(*) FROM cohort)::bigint AS cohort_size
FROM ranked r WHERE r.id = sqlc.arg(area_id)::bigint;
