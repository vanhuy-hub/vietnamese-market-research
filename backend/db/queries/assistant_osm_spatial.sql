-- name: SearchAssistantNamedOSM :many
WITH rules AS (
    SELECT (rule_item ->> 'stored_type')::text AS stored_type,
           (rule_item ->> 'subtype')::text AS subtype,
           (rule_item ->> 'canonical')::text AS canonical
    FROM jsonb_array_elements(sqlc.arg(osm_type_rules)::jsonb) AS rule_item
), needle AS (
    SELECT btrim(regexp_replace(lower(public.unaccent(sqlc.arg(search_name)::text)),
        '[^a-z0-9]+', ' ', 'g')) AS q
), candidates AS MATERIALIZED (
    SELECT f.id, f.osm_type, f.osm_id, COALESCE(r.canonical,f.feature_type)::text AS feature_type,
      COALESCE(f.subtype,'')::text AS subtype, COALESCE(f.name,'')::text AS name,
      f.source_snapshot, f.geom, n.same_name
    FROM gis.osm_features f
    LEFT JOIN rules r ON r.stored_type=f.feature_type AND r.subtype=f.subtype
    CROSS JOIN needle
    CROSS JOIN LATERAL (
       SELECT btrim(regexp_replace(lower(public.unaccent(COALESCE(f.name,''))),
         '[^a-z0-9]+', ' ', 'g')) AS normalized_name
    ) norm
    CROSS JOIN LATERAL (SELECT norm.normalized_name=needle.q AS same_name) n
    WHERE f.is_active AND f.name IS NOT NULL AND length(needle.q)>=2
      AND COALESCE(r.canonical,f.feature_type)=ANY(sqlc.arg(feature_types)::text[])
      AND strpos(' ' || norm.normalized_name || ' ', ' ' || needle.q || ' ')>0
      AND (sqlc.arg(area_id)::bigint=0 OR EXISTS (
         SELECT 1 FROM gis.osm_feature_admin_areas m
         WHERE m.feature_id=f.id AND m.admin_area_id=sqlc.arg(area_id)::bigint
           AND m.boundary_set_id=sqlc.arg(boundary_set_id)::bigint
      ))
), dedup AS (
    SELECT a.* FROM candidates a
    WHERE NOT EXISTS (
        SELECT 1 FROM candidates p WHERE p.id<>a.id AND p.feature_type=a.feature_type
        AND lower(btrim(p.name))=lower(btrim(a.name)) AND p.geom && a.geom
        AND (
            (ST_Dimension(a.geom)=0 AND ST_Dimension(p.geom)=2 AND ST_Covers(p.geom,a.geom))
            OR (a.osm_type='w' AND p.osm_type='r' AND ST_Dimension(a.geom)=2
                AND ST_Dimension(p.geom)=2 AND ST_Covers(p.geom,ST_PointOnSurface(a.geom)))
        )
    )
)
SELECT id, osm_type::text AS osm_type, osm_id, feature_type, subtype, name, source_snapshot
FROM dedup
WHERE same_name OR NOT EXISTS(SELECT 1 FROM dedup WHERE same_name)
ORDER BY name,id LIMIT 6;

-- name: GetAssistantOSMGeometry :one
SELECT f.id,
       ST_X(ST_PointOnSurface(f.geom))::double precision AS longitude,
       ST_Y(ST_PointOnSurface(f.geom))::double precision AS latitude,
       (CASE WHEN ST_Dimension(f.geom)=2 THEN ST_Area(f.geom::geography)/1e6 ELSE 0 END)::double precision AS area_km2,
       COALESCE(m.intersection_area_km2,0)::double precision AS intersection_area_km2,
       (m.feature_id IS NOT NULL)::boolean AS has_membership
FROM gis.osm_features f
LEFT JOIN gis.osm_feature_admin_areas m ON m.feature_id=f.id
   AND m.admin_area_id=sqlc.arg(area_id)::bigint AND m.boundary_set_id=sqlc.arg(boundary_set_id)::bigint
WHERE f.id=sqlc.arg(feature_id)::bigint AND f.is_active
  AND (sqlc.arg(area_id)::bigint=0 OR m.feature_id IS NOT NULL);

-- name: ListAssistantNearbyOSM :many
WITH rules AS (
    SELECT (rule_item ->> 'stored_type')::text AS stored_type,
           (rule_item ->> 'subtype')::text AS subtype,
           (rule_item ->> 'canonical')::text AS canonical
    FROM jsonb_array_elements(sqlc.arg(osm_type_rules)::jsonb) AS rule_item
), anchor AS MATERIALIZED (
    SELECT ST_PointOnSurface(a.geom) AS geom
    FROM gis.admin_areas a
    WHERE a.id=sqlc.arg(anchor_area_id)::bigint
      AND a.boundary_set_id=sqlc.arg(boundary_set_id)::bigint AND a.admin_level IN (1,3)
      AND sqlc.arg(anchor_feature_id)::bigint=0
    UNION ALL
    SELECT ST_PointOnSurface(f.geom) AS geom
    FROM gis.osm_features f WHERE f.id=sqlc.arg(anchor_feature_id)::bigint AND f.is_active
), candidates AS MATERIALIZED (
    SELECT f.id, f.osm_type, f.osm_id, COALESCE(r.canonical,f.feature_type)::text AS feature_type,
      COALESCE(f.subtype,'')::text AS subtype, COALESCE(f.name,'')::text AS name,
      f.source_snapshot, f.geom,
      ST_Distance(f.geom::geography, a.geom::geography)::double precision AS metres
    FROM anchor a
    JOIN gis.osm_features f ON f.is_active AND f.id<>sqlc.arg(anchor_feature_id)::bigint
     -- Broad envelope to use the geometry GiST index; the stored dataset is Vietnam.
     AND f.geom && ST_Expand(a.geom,sqlc.arg(radius_metres)::double precision/75000)
    LEFT JOIN rules r ON r.stored_type=f.feature_type AND r.subtype=f.subtype
    WHERE COALESCE(r.canonical,f.feature_type)=ANY(sqlc.arg(feature_types)::text[])
      AND ST_DWithin(f.geom::geography,a.geom::geography,sqlc.arg(radius_metres)::double precision)
), dedup AS (
    SELECT a.* FROM candidates a
    WHERE NOT EXISTS (
        SELECT 1 FROM candidates p WHERE p.id<>a.id AND p.feature_type=a.feature_type
        AND btrim(a.name)<>'' AND lower(btrim(p.name))=lower(btrim(a.name)) AND p.geom && a.geom
        AND (
            (ST_Dimension(a.geom)=0 AND ST_Dimension(p.geom)=2 AND ST_Covers(p.geom,a.geom))
            OR (a.osm_type='w' AND p.osm_type='r' AND ST_Dimension(a.geom)=2
                AND ST_Dimension(p.geom)=2 AND ST_Covers(p.geom,ST_PointOnSurface(a.geom)))
        )
    )
)
SELECT id, osm_type::text AS osm_type, osm_id, feature_type, subtype, name, source_snapshot,
    metres, count(*) OVER ()::bigint AS total_count
FROM dedup
ORDER BY metres, (btrim(name)=''), name, id LIMIT sqlc.arg(result_limit)::int;

-- name: GetAssistantOSMDistance :one
WITH anchor AS MATERIALIZED (
    SELECT ST_PointOnSurface(a.geom) AS geom
    FROM gis.admin_areas a
    WHERE a.id=sqlc.arg(anchor_area_id)::bigint
      AND a.boundary_set_id=sqlc.arg(boundary_set_id)::bigint AND a.admin_level IN (1,3)
      AND sqlc.arg(anchor_feature_id)::bigint=0
    UNION ALL
    SELECT ST_PointOnSurface(f.geom) AS geom
    FROM gis.osm_features f WHERE f.id=sqlc.arg(anchor_feature_id)::bigint AND f.is_active
)
SELECT ST_Distance(a.geom::geography,f.geom::geography)::double precision AS nearest_metres,
       ST_Distance(a.geom::geography,ST_PointOnSurface(f.geom)::geography)::double precision AS representative_metres
FROM anchor a
JOIN gis.osm_features f ON f.is_active AND f.id=sqlc.arg(target_feature_id)::bigint;

-- name: ListAssistantOSMSpatialRank :many
WITH scoped AS MATERIALIZED (
    SELECT f.id, f.osm_type, f.osm_id, f.feature_type,
       COALESCE(f.subtype,'')::text AS subtype, COALESCE(f.name,'')::text AS name,
       f.source_snapshot, f.geom,
       CASE WHEN f.feature_type='water_body' AND m.intersection_area_km2>0
            THEN m.intersection_area_km2::double precision
            WHEN f.feature_type='peak' AND btrim(f.tags->>'ele') ~ '^-?[0-9]{1,5}([.,][0-9]{1,3})?([ ]*m)?$'
            THEN replace(regexp_replace(btrim(f.tags->>'ele'),'[ ]*m$',''),',','.')::double precision
            ELSE NULL END AS raw_measure
    FROM gis.osm_feature_admin_areas m
    JOIN gis.osm_features f ON f.id=m.feature_id AND f.is_active
    WHERE m.admin_area_id=sqlc.arg(area_id)::bigint AND m.boundary_set_id=sqlc.arg(boundary_set_id)::bigint
      AND ( (sqlc.arg(metric)::text='area' AND f.feature_type='water_body' AND f.subtype IN ('lake','reservoir'))
            OR (sqlc.arg(metric)::text='elevation' AND f.feature_type='peak') )
), dedup AS (
    SELECT a.* FROM scoped a
    WHERE NOT EXISTS (
        SELECT 1 FROM scoped p WHERE p.id<>a.id AND p.feature_type=a.feature_type
        AND btrim(a.name)<>'' AND lower(btrim(p.name))=lower(btrim(a.name)) AND p.geom && a.geom
        AND (
            (ST_Dimension(a.geom)=0 AND ST_Dimension(p.geom)=2 AND ST_Covers(p.geom,a.geom))
            OR (a.osm_type='w' AND p.osm_type='r' AND ST_Dimension(a.geom)=2
                AND ST_Dimension(p.geom)=2 AND ST_Covers(p.geom,ST_PointOnSurface(a.geom)))
        )
    )
), coverage AS (
    SELECT count(*)::bigint AS total_count,
      count(*) FILTER (WHERE raw_measure IS NOT NULL
        AND (sqlc.arg(metric)::text<>'elevation' OR raw_measure BETWEEN -1000 AND 9000))::bigint AS measured_count
    FROM dedup
)
SELECT d.id, d.osm_type::text AS osm_type, d.osm_id, d.feature_type,d.subtype,d.name,d.source_snapshot,
       COALESCE(d.raw_measure,0)::double precision AS measure,c.total_count,c.measured_count
FROM dedup d CROSS JOIN coverage c
WHERE d.raw_measure IS NOT NULL AND (sqlc.arg(metric)::text<>'elevation' OR d.raw_measure BETWEEN -1000 AND 9000)
ORDER BY d.raw_measure DESC, d.name, d.id LIMIT sqlc.arg(result_limit)::int;