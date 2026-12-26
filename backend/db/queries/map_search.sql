-- Map search uses the chosen administrative boundary version throughout.
-- IDs are local gis.admin_areas IDs, not VIETMAP provider IDs.
-- A scope of zero means national; nonzero means self or descendants.
-- The schema caps administrative depth at three. Explicit joins cover both
-- the current province -> commune hierarchy and the legacy district level.

-- name: GetMapSearchScope :one
SELECT jsonb_build_object(
    'area_id', COALESCE(a.id, 0),
    'boundary_code', b.code,
    'code', COALESCE(a.code, ''),
    'name', COALESCE(a.name, 'Việt Nam'),
    'full_name', COALESCE(NULLIF(a.source_properties->>'fullName', ''), a.name, 'Việt Nam'),
    'admin_level', COALESCE(a.admin_level, 0),
    'province_code', COALESCE(CASE
        WHEN a.admin_level = 1 THEN a.code
        WHEN p.admin_level = 1 THEN p.code
        WHEN gp.admin_level = 1 THEN gp.code END, ''),
    'province_name', COALESCE(CASE
        WHEN a.admin_level = 1 THEN a.name
        WHEN p.admin_level = 1 THEN p.name
        WHEN gp.admin_level = 1 THEN gp.name END, ''),
    'ward_name', COALESCE(CASE WHEN a.admin_level = 3 THEN a.name END, '')
)::text AS payload
FROM gis.boundary_sets b
LEFT JOIN gis.admin_areas a
    ON a.id = sqlc.arg(area_id)::bigint
    AND a.boundary_set_id = b.id
    AND a.admin_level BETWEEN 1 AND 3
    AND a.geometry_status = 'available'
    AND a.geom IS NOT NULL
LEFT JOIN gis.admin_areas p
    ON p.id = a.parent_id AND p.boundary_set_id = a.boundary_set_id
LEFT JOIN gis.admin_areas gp
    ON gp.id = p.parent_id AND gp.boundary_set_id = p.boundary_set_id
WHERE b.code = sqlc.arg(boundary_code)::text
  AND (sqlc.arg(area_id)::bigint = 0 OR a.id IS NOT NULL);

-- name: ListMapSearchAreas :many
WITH normalized_query AS (
    SELECT LOWER(public.unaccent(BTRIM(sqlc.arg(search_text)::text))) AS term
), scoped AS (
    SELECT a.id, a.admin_level, a.code,
           LOWER(public.unaccent(a.name)) AS name_key,
           COALESCE(NULLIF(a.source_properties->>'fullName', ''), a.name) AS label,
           LOWER(public.unaccent(COALESCE(NULLIF(a.source_properties->>'fullName', ''), a.name))) AS label_key,
           LOWER(public.unaccent(CONCAT_WS(' ', CASE a.admin_type
               WHEN 'municipality' THEN 'Thành phố'
               WHEN 'province' THEN 'Tỉnh'
               WHEN 'district' THEN 'Huyện'
               WHEN 'ward' THEN 'Phường'
               WHEN 'commune' THEN 'Xã'
               WHEN 'township' THEN 'Thị trấn'
               WHEN 'special_zone' THEN 'Đặc khu'
           END, a.name))) AS prefixed_key,
           CONCAT_WS(', ',
               CASE WHEN p.admin_level IN (1, 2)
                   THEN COALESCE(NULLIF(p.source_properties->>'fullName', ''), p.name) END,
               CASE WHEN gp.admin_level = 1
                   THEN COALESCE(NULLIF(gp.source_properties->>'fullName', ''), gp.name) END
           ) AS subtitle
    FROM gis.admin_areas a
    JOIN gis.boundary_sets b ON b.id = a.boundary_set_id
    LEFT JOIN gis.admin_areas p ON p.id = a.parent_id AND p.boundary_set_id = a.boundary_set_id
    LEFT JOIN gis.admin_areas gp ON gp.id = p.parent_id AND gp.boundary_set_id = p.boundary_set_id
    WHERE b.code = sqlc.arg(boundary_code)::text
      AND a.admin_level BETWEEN 1 AND 3
      AND a.geometry_status = 'available'
      AND a.geom IS NOT NULL
      AND (sqlc.arg(area_id)::bigint = 0
           OR a.id = sqlc.arg(area_id)::bigint
           OR p.id = sqlc.arg(area_id)::bigint
           OR gp.id = sqlc.arg(area_id)::bigint)
)
SELECT jsonb_build_object(
    'kind', 'area',
    'area_id', s.id,
    'label', s.label,
    'subtitle', COALESCE(NULLIF(s.subtitle, ''), 'Việt Nam')
)::text AS payload
FROM scoped s CROSS JOIN normalized_query q
WHERE q.term <> '' AND (
    STRPOS(s.name_key, q.term) > 0
    OR STRPOS(s.label_key, q.term) > 0
    OR STRPOS(s.prefixed_key, q.term) > 0
    OR s.code = q.term
)
ORDER BY CASE
    WHEN s.name_key = q.term OR s.label_key = q.term OR s.prefixed_key = q.term OR s.code = q.term THEN 0
    WHEN STRPOS(s.name_key, q.term) = 1 OR STRPOS(s.label_key, q.term) = 1 OR STRPOS(s.prefixed_key, q.term) = 1 THEN 1
    ELSE 2
END, s.admin_level, s.label, s.id
LIMIT 8;

-- name: ResolveMapSearchArea :one
SELECT jsonb_build_object(
    'kind', 'area',
    'label', COALESCE(NULLIF(a.source_properties->>'fullName', ''), a.name),
    'subtitle', COALESCE(NULLIF(CONCAT_WS(', ',
        CASE WHEN p.admin_level IN (1, 2)
            THEN COALESCE(NULLIF(p.source_properties->>'fullName', ''), p.name) END,
        CASE WHEN gp.admin_level = 1
            THEN COALESCE(NULLIF(gp.source_properties->>'fullName', ''), gp.name) END
    ), ''), 'Việt Nam'),
    'geometry', ST_AsGeoJSON(a.geom)::jsonb,
    'bbox', jsonb_build_array(
        ST_XMin(a.geom::box3d), ST_YMin(a.geom::box3d),
        ST_XMax(a.geom::box3d), ST_YMax(a.geom::box3d)
    )
)::text AS payload
FROM gis.admin_areas a
JOIN gis.boundary_sets b ON b.id = a.boundary_set_id
LEFT JOIN gis.admin_areas p ON p.id = a.parent_id AND p.boundary_set_id = a.boundary_set_id
LEFT JOIN gis.admin_areas gp ON gp.id = p.parent_id AND gp.boundary_set_id = p.boundary_set_id
WHERE b.code = sqlc.arg(boundary_code)::text
  AND a.id = sqlc.arg(target_area_id)::bigint
  AND a.admin_level BETWEEN 1 AND 3
  AND a.geometry_status = 'available'
  AND a.geom IS NOT NULL
  AND (sqlc.arg(area_id)::bigint = 0
       OR a.id = sqlc.arg(area_id)::bigint
       OR p.id = sqlc.arg(area_id)::bigint
       OR gp.id = sqlc.arg(area_id)::bigint);

-- name: MapSearchScopeCoversPoint :one
WITH point AS (
    SELECT ST_SetSRID(ST_MakePoint(sqlc.arg(lon)::double precision, sqlc.arg(lat)::double precision), 4326) AS geom
)
SELECT EXISTS (
    SELECT 1
    FROM gis.admin_areas a
    JOIN gis.boundary_sets b ON b.id = a.boundary_set_id
    CROSS JOIN point
    WHERE b.code = sqlc.arg(boundary_code)::text
      AND (
          (sqlc.arg(area_id)::bigint = 0 AND a.admin_level = 1)
          OR (sqlc.arg(area_id)::bigint <> 0 AND a.id = sqlc.arg(area_id)::bigint AND a.admin_level BETWEEN 1 AND 3)
      )
      AND a.geometry_status = 'available'
      AND a.geom IS NOT NULL
      AND a.geom && point.geom
      AND ST_Covers(a.geom, point.geom)
) AS covered;
