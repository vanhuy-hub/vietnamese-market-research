-- name: CountDanangEnterpriseImportWards :one
SELECT count(*)::bigint
FROM gis.admin_areas a
JOIN gis.admin_areas p ON p.id = a.parent_id AND p.boundary_set_id = a.boundary_set_id
JOIN gis.boundary_sets b ON b.id = a.boundary_set_id
WHERE b.code = 'vn_admin_2025_34'
  AND p.admin_level = 1 AND p.code = '48' AND a.admin_level = 3;

-- name: FindDanangEnterpriseWards :many
SELECT a.id, a.boundary_set_id, a.code
FROM gis.admin_areas a
JOIN gis.admin_areas p ON p.id = a.parent_id AND p.boundary_set_id = a.boundary_set_id
JOIN gis.boundary_sets b ON b.id = a.boundary_set_id
WHERE b.code = 'vn_admin_2025_34'
  AND p.admin_level = 1 AND p.code = '48' AND a.admin_level = 3
  AND ST_Covers(a.geom, ST_SetSRID(ST_MakePoint(
      sqlc.arg(longitude)::double precision, sqlc.arg(latitude)::double precision
  ), 4326))
ORDER BY a.id;

-- name: UpsertDanangEnterprise :one
INSERT INTO business.enterprises AS e (
    tax_code, name, industry_code, industry_name, industry_group, office_address,
    source, source_key, source_file, source_sha256, import_snapshot_at, raw_data
)
VALUES (
    nullif(sqlc.arg(tax_code)::text, ''), sqlc.arg(name)::text,
    nullif(sqlc.arg(industry_code)::text, ''), nullif(sqlc.arg(industry_name)::text, ''),
    nullif(sqlc.arg(industry_group)::text, ''), sqlc.arg(office_address)::text,
    'danang_supporting_industries', sqlc.arg(source_key)::text,
    sqlc.arg(source_file)::text, sqlc.arg(file_hash)::text,
    sqlc.arg(snapshot_at)::text::timestamptz, sqlc.arg(raw_data)::jsonb
)
ON CONFLICT (source, source_key) DO UPDATE SET
    tax_code = EXCLUDED.tax_code,
    name = EXCLUDED.name,
    industry_code = EXCLUDED.industry_code,
    industry_name = EXCLUDED.industry_name,
    industry_group = EXCLUDED.industry_group,
    office_address = EXCLUDED.office_address,
    source_file = EXCLUDED.source_file,
    source_sha256 = EXCLUDED.source_sha256,
    import_snapshot_at = EXCLUDED.import_snapshot_at,
    raw_data = EXCLUDED.raw_data,
    updated_at = now()
WHERE e.import_snapshot_at <= EXCLUDED.import_snapshot_at
RETURNING id;

-- name: UpsertDanangEnterpriseOfficeLocation :execrows
INSERT INTO business.enterprise_locations AS l (
    enterprise_id, location_key, location_type, address, geom,
    boundary_set_id, admin_area_id, location_source, location_accuracy,
    verification_status, location_evidence, geocoded_at, import_snapshot_at
)
VALUES (
    sqlc.arg(enterprise_id)::bigint, 'office', 'office', sqlc.arg(address)::text,
    ST_SetSRID(ST_MakePoint(sqlc.arg(longitude)::double precision, sqlc.arg(latitude)::double precision), 4326),
    sqlc.arg(boundary_set_id)::bigint, sqlc.arg(admin_area_id)::bigint,
    sqlc.arg(location_source)::text, sqlc.arg(location_accuracy)::text,
    'unverified', sqlc.arg(location_evidence)::jsonb, sqlc.arg(geocoded_at)::text::timestamptz,
    sqlc.arg(snapshot_at)::text::timestamptz
)
ON CONFLICT (enterprise_id, location_key) DO UPDATE SET
    address = EXCLUDED.address, geom = EXCLUDED.geom,
    boundary_set_id = EXCLUDED.boundary_set_id, admin_area_id = EXCLUDED.admin_area_id,
    location_source = EXCLUDED.location_source, location_accuracy = EXCLUDED.location_accuracy,
    verification_status = EXCLUDED.verification_status, location_evidence = EXCLUDED.location_evidence,
    geocoded_at = EXCLUDED.geocoded_at, import_snapshot_at = EXCLUDED.import_snapshot_at,
    updated_at = now()
WHERE l.verification_status <> 'verified'
  AND l.import_snapshot_at <= EXCLUDED.import_snapshot_at;

-- name: MarkDanangEnterpriseOfficeForRecheck :execrows
UPDATE business.enterprise_locations
SET verification_status = 'needs_recheck',
    import_snapshot_at = sqlc.arg(snapshot_at)::text::timestamptz, updated_at = now()
WHERE enterprise_id = sqlc.arg(enterprise_id)::bigint AND location_key = 'office'
  AND verification_status <> 'verified'
  AND import_snapshot_at <= sqlc.arg(snapshot_at)::text::timestamptz;



-- name: GetEnterpriseDirectoryArea :one
SELECT a.id
FROM gis.admin_areas a
JOIN gis.boundary_sets b ON b.id = a.boundary_set_id
WHERE a.id = sqlc.arg(area_id)::bigint
  AND b.code = sqlc.arg(boundary_code)::text
  AND a.admin_level IN (1, 3);

-- name: ListEnterpriseDirectoryLocations :many
SELECT
    e.id AS enterprise_id,
    l.id AS location_id,
    e.name,
    coalesce(e.tax_code, '')::text AS tax_code,
    coalesce(e.industry_code, '')::text AS industry_code,
    coalesce(e.industry_name, '')::text AS industry_name,
    coalesce(e.industry_group, '')::text AS industry_group,
    coalesce(e.status, '')::text AS enterprise_status,
    l.address,
    l.location_type,
    ward.id AS ward_id,
    ward.code AS ward_code,
    coalesce(ward.source_properties->>'fullName', ward.name)::text AS ward_name,
    ST_X(l.geom)::double precision AS longitude,
    ST_Y(l.geom)::double precision AS latitude,
    l.location_accuracy,
    l.verification_status,
    l.location_source,
    e.source,
    l.geocoded_at,
    coalesce(e.raw_data->>'production_start_year', '')::text AS production_start_year,
    coalesce(e.raw_data->>'employees_raw', '')::text AS employees_raw,
    coalesce(e.raw_data->>'site_area_raw', '')::text AS site_area_raw,
    coalesce(e.raw_data->>'website', '')::text AS website
FROM gis.admin_areas target
JOIN gis.boundary_sets b ON b.id = target.boundary_set_id
JOIN gis.admin_areas ward ON ward.boundary_set_id = target.boundary_set_id
  AND ward.admin_level = 3
  AND ((target.admin_level = 1 AND ward.parent_id = target.id)
       OR (target.admin_level = 3 AND ward.id = target.id))
JOIN business.enterprise_locations l ON l.admin_area_id = ward.id
  AND l.boundary_set_id = ward.boundary_set_id
JOIN business.enterprises e ON e.id = l.enterprise_id
WHERE target.id = sqlc.arg(area_id)::bigint
  AND b.code = sqlc.arg(boundary_code)::text
  AND l.verification_status IN ('unverified', 'verified')
ORDER BY e.name, e.id, l.id
LIMIT sqlc.arg(result_limit)::integer;


-- name: QueryMCPEnterpriseDirectory :one
WITH args AS (
    SELECT sqlc.arg(request_json)::text::jsonb AS j
), p AS (
    SELECT j->>'mode' AS mode, j->>'query' AS term, j->>'industry' AS industry,
        (j->>'area_id')::bigint AS area_id, j->>'boundary_code' AS boundary_code,
        (j->>'enterprise_id')::bigint AS enterprise_id,
        (j->>'limit')::integer AS row_limit, (j->>'radius_m')::double precision AS radius_m,
        ST_SetSRID(ST_MakePoint((j->>'longitude')::double precision,
            (j->>'latitude')::double precision),4326) AS anchor
    FROM args
), scope AS (
    SELECT a.id, a.name, a.admin_level
    FROM p JOIN gis.admin_areas a ON a.id=p.area_id
    JOIN gis.boundary_sets b ON b.id=a.boundary_set_id AND b.code=p.boundary_code
    WHERE a.admin_level IN (1,3)
), matches AS (
    SELECT e.id, e.name, e.tax_code, e.industry_code, e.industry_name, e.industry_group,
        e.office_address, e.source_file, e.source_updated_at, e.status, e.established_date,
        e.raw_data->>'production_start_year' AS production_start_year,
        e.raw_data->>'employees_raw' AS employees_as_reported,
        e.raw_data->>'site_area_raw' AS site_area_as_reported,
        loc.ward_id, loc.ward_code, loc.ward_name, loc.latitude, loc.longitude,
        loc.location_accuracy, loc.verification_status, loc.geocoded_at, loc.distance_m
    FROM p CROSS JOIN business.enterprises e
    LEFT JOIN LATERAL (
        SELECT w.id AS ward_id, w.code AS ward_code, w.name AS ward_name,
            ST_Y(l.geom) AS latitude, ST_X(l.geom) AS longitude,
            l.location_accuracy, l.verification_status, l.geocoded_at,
            CASE WHEN p.mode='nearby' THEN round(ST_Distance(l.geom::geography,p.anchor::geography)::numeric,2) END AS distance_m
        FROM business.enterprise_locations l
        JOIN gis.admin_areas w ON w.id=l.admin_area_id AND w.boundary_set_id=l.boundary_set_id AND w.admin_level=3
        JOIN gis.boundary_sets b ON b.id=l.boundary_set_id AND b.code=p.boundary_code
        WHERE l.enterprise_id=e.id AND l.location_key='office'
          AND l.verification_status IN ('unverified','verified')
          AND (p.area_id=0 OR EXISTS (
              SELECT 1 FROM scope s
              WHERE (s.admin_level=3 AND s.id=w.id) OR (s.admin_level=1 AND s.id=w.parent_id)
          ))
          AND (p.mode<>'nearby' OR ST_DWithin(l.geom::geography,p.anchor::geography,p.radius_m))
    ) loc ON true
    WHERE e.source='danang_supporting_industries'
      AND (p.enterprise_id=0 OR e.id=p.enterprise_id)
      AND (p.area_id=0 AND p.mode<>'nearby' OR loc.ward_id IS NOT NULL)
      AND (p.term='' OR e.tax_code=p.term OR strpos(lower(public.unaccent(e.name)),lower(public.unaccent(p.term)))>0)
      AND (p.industry='' OR e.industry_code=p.industry OR strpos(
          lower(public.unaccent(concat_ws(' ',e.industry_group,e.industry_name))),lower(public.unaccent(p.industry)))>0)
), page AS (
    SELECT * FROM matches WHERE (SELECT mode FROM p)<>'statistics'
    ORDER BY distance_m NULLS LAST, name, id
    LIMIT (SELECT row_limit FROM p)
), industries AS (
    SELECT coalesce(nullif(industry_group,''),'Chưa phân nhóm') AS industry_group, count(*) AS enterprise_count
    FROM matches WHERE (SELECT mode FROM p)='statistics'
    GROUP BY 1 ORDER BY 2 DESC,1 LIMIT (SELECT row_limit FROM p)
), wards AS (
    SELECT ward_code, ward_name, count(*) AS enterprise_count
    FROM matches WHERE ward_id IS NOT NULL AND (SELECT mode FROM p)='statistics'
    GROUP BY ward_code,ward_name ORDER BY 3 DESC,1 LIMIT (SELECT row_limit FROM p)
)
SELECT jsonb_build_object(
    'scope_valid', p.area_id=0 OR EXISTS(SELECT 1 FROM scope),
    'area_id',p.area_id,'area_name',(SELECT name FROM scope),'boundary_code',p.boundary_code,
    'matched_count',(SELECT count(*) FROM matches),
    'located_count',(SELECT count(*) FROM matches WHERE ward_id IS NOT NULL),
    'truncated',p.mode<>'statistics' AND (SELECT count(*) FROM matches)>p.row_limit,
    'group_limit',p.row_limit,
    'radius_m',CASE WHEN p.mode='nearby' THEN p.radius_m END,
    'items',coalesce((SELECT jsonb_agg(to_jsonb(page) ORDER BY distance_m NULLS LAST,name,id) FROM page),'[]'::jsonb),
    'industry_groups',coalesce((SELECT jsonb_agg(to_jsonb(industries) ORDER BY enterprise_count DESC,industry_group) FROM industries),'[]'::jsonb),
    'wards',coalesce((SELECT jsonb_agg(to_jsonb(wards) ORDER BY enterprise_count DESC,ward_code) FROM wards),'[]'::jsonb)
)::text
FROM p;
