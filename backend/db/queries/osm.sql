-- name: ResolveOSMBoundarySet :one
SELECT id
FROM gis.boundary_sets
WHERE (
    sqlc.arg(boundary_code)::text <> ''
    AND code = sqlc.arg(boundary_code)::text
) OR (
    sqlc.arg(boundary_code)::text = ''
    AND is_active
)
ORDER BY is_active DESC, id DESC
LIMIT 1;

-- name: GetOSMAdminArea :one
SELECT id, code, name, admin_level
FROM gis.admin_areas
WHERE boundary_set_id = sqlc.arg(boundary_set_id)::bigint
  AND id = sqlc.arg(area_id)::bigint
  AND admin_level IN (1, 3)
  AND geom IS NOT NULL;

-- name: ListOSMFeatures :many
WITH rules AS (
    SELECT (rule_item ->> 'stored_type')::text AS stored_type,
           (rule_item ->> 'subtype')::text AS subtype,
           (rule_item ->> 'canonical')::text AS canonical
    FROM jsonb_array_elements(sqlc.arg(osm_type_rules)::jsonb) AS rule_item
), bounds AS (
    SELECT ST_MakeEnvelope(
        sqlc.arg(min_longitude)::double precision,
        sqlc.arg(min_latitude)::double precision,
        sqlc.arg(max_longitude)::double precision,
        sqlc.arg(max_latitude)::double precision,
        4326
    ) AS geom
), local_bounds AS (
    SELECT CASE WHEN sqlc.arg(area_id)::bigint = 0 THEN bounds.geom
                ELSE ST_Intersection(bounds.geom, area.geom) END AS geom
    FROM bounds
    LEFT JOIN gis.admin_areas area
      ON area.id = sqlc.arg(area_id)::bigint
     AND area.boundary_set_id = sqlc.arg(boundary_set_id)::bigint
), spatial_features AS MATERIALIZED (
    SELECT
        feature.id,
        feature.osm_type,
        feature.osm_id,
        COALESCE(r.canonical,feature.feature_type)::text AS feature_type,
        feature.subtype,
        feature.name,
        feature.source_snapshot,
        feature.geom
    FROM gis.osm_features AS feature
    LEFT JOIN rules r ON r.stored_type=feature.feature_type AND r.subtype=feature.subtype
    CROSS JOIN bounds
    WHERE feature.is_active
      AND COALESCE(r.canonical,feature.feature_type) = ANY(sqlc.arg(feature_types)::text[])
      AND feature.geom && bounds.geom
      AND ST_Intersects(feature.geom, bounds.geom)
), filtered_features AS MATERIALIZED (
    SELECT feature.*
    FROM spatial_features AS feature
    CROSS JOIN local_bounds
    WHERE (
        sqlc.arg(area_id)::bigint = 0
        OR EXISTS (
            SELECT 1
            FROM gis.osm_feature_admin_areas AS membership
            WHERE membership.feature_id = feature.id
              AND membership.boundary_set_id = sqlc.arg(boundary_set_id)::bigint
              AND membership.admin_area_id = sqlc.arg(area_id)::bigint
        )
    )
    AND (
        feature.feature_type NOT IN ('local_road', 'alley', 'service_road', 'path')
        OR ST_Intersects(feature.geom, local_bounds.geom)
    )
    ORDER BY feature.feature_type, feature.id
    LIMIT sqlc.arg(result_limit)::integer
), selected AS MATERIALIZED (
    SELECT
        feature.id,
        feature.osm_type::text AS osm_type,
        feature.osm_id,
        feature.feature_type,
        COALESCE(feature.subtype, '')::text AS subtype,
        COALESCE(feature.name, '')::text AS name,
        feature.source_snapshot,
        CASE
            WHEN feature.feature_type IN ('local_road', 'alley', 'service_road', 'path')
                THEN ST_CollectionExtract(ST_Intersection(feature.geom, local_bounds.geom), 2)
            WHEN feature.feature_type IN (
                'railway_station', 'hospital', 'university'
            ) AND ST_Dimension(feature.geom) > 0
                THEN ST_PointOnSurface(feature.geom)
            WHEN ST_Dimension(feature.geom) = 0
                THEN feature.geom
            ELSE ST_SimplifyPreserveTopology(
                ST_Intersection(feature.geom, bounds.geom),
                sqlc.arg(simplify_tolerance)::double precision
            )
        END AS response_geom
    FROM filtered_features AS feature
    CROSS JOIN bounds
    CROSS JOIN local_bounds
)
SELECT
    id,
    osm_type,
    osm_id,
    feature_type,
    subtype,
    name,
    source_snapshot,
    ST_AsGeoJSON(response_geom, 6)::text AS geometry_json
FROM selected
WHERE response_geom IS NOT NULL
  AND NOT ST_IsEmpty(response_geom)
ORDER BY feature_type, id
;

-- name: GetOSMFeatureByID :one
SELECT
    id,
    osm_type::text AS osm_type,
    osm_id,
    feature_type,
    COALESCE(subtype, '')::text AS subtype,
    COALESCE(name, '')::text AS name,
    tags::text AS tags_json,
    source_snapshot,
    ST_AsGeoJSON(geom, 7)::text AS geometry_json
FROM gis.osm_features
WHERE id = sqlc.arg(feature_id)::bigint
  AND is_active;

-- name: GetOSMSummaryByArea :many
WITH rules AS (
    SELECT (rule_item ->> 'stored_type')::text AS stored_type,
           (rule_item ->> 'subtype')::text AS subtype,
           (rule_item ->> 'canonical')::text AS canonical
    FROM jsonb_array_elements(sqlc.arg(osm_type_rules)::jsonb) AS rule_item
), area_features AS MATERIALIZED (
    SELECT
        feature.id,
        feature.osm_type,
        COALESCE(r.canonical,feature.feature_type)::text AS feature_type,
        feature.name,
        feature.source_snapshot,
        feature.geom,
        membership.intersection_length_km,
        membership.intersection_area_km2
    FROM gis.osm_feature_admin_areas AS membership
    JOIN gis.osm_features AS feature
      ON feature.id = membership.feature_id
     AND feature.is_active
    LEFT JOIN rules r ON r.stored_type=feature.feature_type AND r.subtype=feature.subtype
    WHERE membership.boundary_set_id = sqlc.arg(boundary_set_id)::bigint
      AND membership.admin_area_id = sqlc.arg(area_id)::bigint
), deduplicated AS (
    SELECT candidate.*
    FROM area_features AS candidate
    WHERE NOT EXISTS (
        SELECT 1
        FROM area_features AS preferred
        WHERE preferred.id <> candidate.id
          AND preferred.feature_type = candidate.feature_type
          AND candidate.name IS NOT NULL
          AND preferred.name IS NOT NULL
          AND lower(btrim(preferred.name)) = lower(btrim(candidate.name))
          AND (
              (
                  ST_Dimension(candidate.geom) = 0
                  AND ST_Dimension(preferred.geom) = 2
                  AND ST_Covers(preferred.geom, candidate.geom)
              )
              OR (
                  candidate.osm_type = 'w'
                  AND preferred.osm_type = 'r'
                  AND ST_Dimension(candidate.geom) = 2
                  AND ST_Dimension(preferred.geom) = 2
                  AND ST_Covers(
                      preferred.geom,
                      ST_PointOnSurface(candidate.geom)
                  )
              )
          )
    )
)
SELECT
    feature_type,
    count(*)::bigint AS feature_count,
    COALESCE(
        sum(intersection_length_km), 0
    )::double precision AS length_km,
    COALESCE(
        sum(intersection_area_km2), 0
    )::double precision AS area_km2,
    COALESCE(CASE WHEN count(source_snapshot) = count(*) AND min(source_snapshot) = max(source_snapshot)
        THEN max(source_snapshot) END, '')::text AS source_snapshot
FROM deduplicated
GROUP BY feature_type
ORDER BY feature_type;
