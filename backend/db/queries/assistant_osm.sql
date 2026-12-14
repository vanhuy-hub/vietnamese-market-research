-- name: ListAssistantOSMFeaturesByArea :many
WITH rules AS (
    SELECT (rule_item ->> 'stored_type')::text AS stored_type,
           (rule_item ->> 'subtype')::text AS subtype,
           (rule_item ->> 'canonical')::text AS canonical
    FROM jsonb_array_elements(sqlc.arg(osm_type_rules)::jsonb) AS rule_item
), area_features AS MATERIALIZED (
    SELECT f.id, f.osm_type, f.osm_id, COALESCE(r.canonical,f.feature_type)::text AS feature_type, f.subtype, f.name, f.source_snapshot, f.geom
    FROM gis.osm_feature_admin_areas m
    JOIN gis.osm_features f ON f.id = m.feature_id AND f.is_active
    LEFT JOIN rules r ON r.stored_type=f.feature_type AND r.subtype=f.subtype
    WHERE m.boundary_set_id = sqlc.arg(boundary_set_id)::bigint
      AND m.admin_area_id = sqlc.arg(area_id)::bigint
      AND COALESCE(r.canonical,f.feature_type) = ANY(sqlc.arg(feature_types)::text[])
      AND (sqlc.arg(search_name)::text = '' OR strpos(lower(public.unaccent(COALESCE(f.name, ''))),
             lower(public.unaccent(sqlc.arg(search_name)::text))) > 0)
      AND (NOT sqlc.arg(named_only)::boolean OR NULLIF(btrim(f.name),'') IS NOT NULL)
), dedup AS (
    SELECT a.* FROM area_features a
    WHERE NOT EXISTS (
        SELECT 1 FROM area_features p
        WHERE p.id <> a.id AND p.feature_type = a.feature_type
          AND lower(btrim(p.name)) = lower(btrim(a.name))
          AND ((ST_Dimension(a.geom) = 0 AND ST_Dimension(p.geom) = 2 AND ST_Covers(p.geom,a.geom))
            OR (a.osm_type = 'w' AND p.osm_type = 'r' AND ST_Dimension(a.geom) = 2
                AND ST_Dimension(p.geom) = 2 AND ST_Covers(p.geom,ST_PointOnSurface(a.geom))))
    )
)
SELECT id, osm_type::text AS osm_type, osm_id, feature_type,
       COALESCE(subtype,'')::text AS subtype, COALESCE(name,'')::text AS name,
       source_snapshot, count(*) OVER ()::bigint AS total_count
FROM dedup
ORDER BY (NULLIF(btrim(name),'') IS NULL), feature_type, name, id
LIMIT sqlc.arg(page_size)::integer OFFSET sqlc.arg(page_offset)::integer;

-- name: AssistantOSMFeatureInArea :one
SELECT EXISTS (
  SELECT 1 FROM gis.osm_feature_admin_areas m JOIN gis.osm_features f ON f.id=m.feature_id AND f.is_active
  WHERE m.boundary_set_id=sqlc.arg(boundary_set_id)::bigint AND m.admin_area_id=sqlc.arg(area_id)::bigint
    AND m.feature_id=sqlc.arg(feature_id)::bigint
 )::boolean;

-- name: ListAssistantOSMFeatureWards :many
WITH RECURSIVE wards AS (
    SELECT a.id, a.parent_id, a.boundary_set_id, a.admin_level,
           COALESCE(a.source_properties->>'fullName',a.name)::text AS full_name
    FROM gis.osm_feature_admin_areas m
    JOIN gis.osm_features f ON f.id=m.feature_id AND f.is_active
    JOIN gis.admin_areas a ON a.id=m.admin_area_id AND a.boundary_set_id=m.boundary_set_id AND a.admin_level=3
    WHERE m.boundary_set_id=sqlc.arg(boundary_set_id)::bigint AND m.feature_id=sqlc.arg(feature_id)::bigint
), ancestors AS (
    SELECT w.id AS ward_id, p.id, p.parent_id, p.boundary_set_id, p.admin_level
    FROM wards w
    JOIN gis.admin_areas p ON p.id=w.parent_id AND p.boundary_set_id=w.boundary_set_id AND p.admin_level<w.admin_level
    WHERE sqlc.arg(area_id)::bigint>0
    UNION ALL
    SELECT child.ward_id, p.id, p.parent_id, p.boundary_set_id, p.admin_level
    FROM ancestors child
    JOIN gis.admin_areas p ON p.id=child.parent_id AND p.boundary_set_id=child.boundary_set_id AND p.admin_level<child.admin_level
    WHERE child.admin_level>1
)
SELECT w.id,w.full_name
FROM wards w
WHERE sqlc.arg(area_id)::bigint=0 OR w.id=sqlc.arg(area_id)::bigint OR EXISTS (
    SELECT 1 FROM ancestors p
    WHERE p.ward_id=w.id AND p.admin_level=1 AND p.id=sqlc.arg(area_id)::bigint
)
ORDER BY w.full_name,w.id
LIMIT 12;