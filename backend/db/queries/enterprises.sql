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
    ARRAY(SELECT s.source FROM business.enterprise_sources s WHERE s.enterprise_id=e.id ORDER BY s.source)::text[] AS sources,
    ARRAY(SELECT c.label FROM business.enterprise_sources s JOIN business.enterprise_catalogs c ON c.source=s.source
        WHERE s.enterprise_id=e.id ORDER BY s.source)::text[] AS source_labels,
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
), input AS (
    SELECT j->>'mode' AS mode, j->>'query' AS term, j->>'industry' AS industry, coalesce(nullif(j->>'source',''),'all') AS source,
        (j->>'area_id')::bigint AS area_id, j->>'boundary_code' AS boundary_code,
        (j->>'enterprise_id')::bigint AS enterprise_id, coalesce((j->>'anchor_feature_id')::bigint,0) AS anchor_feature_id,
        (j->>'limit')::integer AS row_limit, (j->>'radius_m')::double precision AS radius_m,
        ST_SetSRID(ST_MakePoint((j->>'longitude')::double precision,
            (j->>'latitude')::double precision),4326) AS anchor
    FROM args
), city AS (
    SELECT a.id, a.boundary_set_id, a.name
    FROM input i JOIN gis.boundary_sets b ON b.code=i.boundary_code
    JOIN gis.admin_areas a ON a.boundary_set_id=b.id AND a.admin_level=1 AND a.code='48'
), p AS (
    SELECT i.*, f.id AS resolved_anchor_id, f.name AS anchor_name, f.source_snapshot AS anchor_snapshot,
           CASE WHEN i.anchor_feature_id>0 THEN f.geom ELSE i.anchor END AS search_geom
    FROM input i LEFT JOIN LATERAL (
        SELECT f.id, f.name, f.source_snapshot, f.geom
        FROM gis.osm_features f
        JOIN gis.osm_feature_admin_areas m ON m.feature_id=f.id
        JOIN city c ON c.id=m.admin_area_id AND c.boundary_set_id=m.boundary_set_id
        WHERE f.id=i.anchor_feature_id AND f.is_active AND f.geom IS NOT NULL AND NOT ST_IsEmpty(f.geom)
        LIMIT 1
    ) f ON true
), scope AS (
    SELECT a.id, a.name, a.admin_level
    FROM p JOIN gis.admin_areas a ON a.id=p.area_id
    JOIN gis.boundary_sets b ON b.id=a.boundary_set_id AND b.code=p.boundary_code
    JOIN city c ON c.boundary_set_id=a.boundary_set_id
    WHERE (a.admin_level=1 AND a.id=c.id) OR (a.admin_level=3 AND a.parent_id=c.id)
), matches AS (
    SELECT e.id, member.name, member.tax_code, member.industry_code, member.industry_name, member.industry_group,
        member.office_address, member.source_file, member.import_snapshot_at, e.status, e.established_date,
        member.source AS source,
        (SELECT c.label FROM business.enterprise_catalogs c WHERE c.source=member.source) AS source_label,
        ARRAY(SELECT s.source FROM business.enterprise_sources s WHERE s.enterprise_id=e.id ORDER BY s.source)::text[] AS sources,
        member.raw_data->>'production_start_year' AS production_start_year,
        member.raw_data->>'employees_raw' AS employees_as_reported,
        member.raw_data->>'site_area_raw' AS site_area_as_reported,
        loc.ward_id, loc.ward_code, loc.ward_name, loc.latitude, loc.longitude,
        loc.location_accuracy, loc.verification_status, loc.geocoded_at, loc.distance_m
    FROM p CROSS JOIN business.enterprises e
    JOIN LATERAL (
        SELECT s.*
        FROM business.enterprise_sources s
        WHERE s.enterprise_id=e.id AND (p.source='all' OR s.source=p.source)
          AND (p.term='' OR s.tax_code=p.term OR strpos(lower(public.unaccent(s.name)),lower(public.unaccent(p.term)))>0)
          AND (p.industry='' OR s.industry_code=p.industry OR strpos(
              lower(public.unaccent(concat_ws(' ',s.industry_group,s.industry_name))),lower(public.unaccent(p.industry)))>0)
        ORDER BY EXISTS (
            SELECT 1 FROM business.enterprise_locations l
            JOIN gis.admin_areas w ON w.id=l.admin_area_id AND w.boundary_set_id=l.boundary_set_id AND w.admin_level=3
            JOIN city c ON c.id=w.parent_id AND c.boundary_set_id=w.boundary_set_id
            WHERE l.enterprise_id=e.id AND l.location_key='office'
              AND lower(regexp_replace(btrim(l.address),'[[:space:]]+',' ','g'))=
                  lower(regexp_replace(btrim(s.office_address),'[[:space:]]+',' ','g'))
              AND l.verification_status IN ('unverified','verified')
              AND (p.area_id=0 OR EXISTS (SELECT 1 FROM scope sc WHERE sc.id=w.id OR sc.id=w.parent_id))
              AND (p.mode<>'nearby' OR ST_DWithin(l.geom::geography,p.search_geom::geography,p.radius_m))
          ) DESC, (s.source=e.source) DESC, s.import_snapshot_at DESC, s.source
        LIMIT 1
    ) member ON true
    LEFT JOIN LATERAL (
        SELECT w.id AS ward_id, w.code AS ward_code, w.name AS ward_name,
            ST_Y(l.geom) AS latitude, ST_X(l.geom) AS longitude,
            l.location_accuracy, l.verification_status, l.geocoded_at,
            CASE WHEN p.mode='nearby' THEN round(ST_Distance(l.geom::geography,p.search_geom::geography)::numeric,2) END AS distance_m
        FROM business.enterprise_locations l
        JOIN gis.admin_areas w ON w.id=l.admin_area_id AND w.boundary_set_id=l.boundary_set_id AND w.admin_level=3
        JOIN city c ON c.id=w.parent_id AND c.boundary_set_id=w.boundary_set_id
        WHERE l.enterprise_id=e.id AND l.location_key='office'
          AND lower(regexp_replace(btrim(l.address),'[[:space:]]+',' ','g')) =
              lower(regexp_replace(btrim(member.office_address),'[[:space:]]+',' ','g'))
          AND l.verification_status IN ('unverified','verified')
          -- Include the same unverified/verified map locations; retain source/address matching.
          AND (p.area_id=0 OR EXISTS (
              SELECT 1 FROM scope s
              WHERE (s.admin_level=3 AND s.id=w.id) OR (s.admin_level=1 AND s.id=w.parent_id)
          ))
          AND (p.mode<>'nearby' OR ST_DWithin(l.geom::geography,p.search_geom::geography,p.radius_m))
        ORDER BY (l.verification_status='verified') DESC, l.geocoded_at DESC NULLS LAST, l.id
        LIMIT 1
    ) loc ON true
    WHERE EXISTS(SELECT 1 FROM city) AND (p.enterprise_id=0 OR e.id=p.enterprise_id)
      AND (p.area_id=0 AND p.mode<>'nearby' OR loc.ward_id IS NOT NULL)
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
    'scope_valid', EXISTS(SELECT 1 FROM city) AND (p.area_id=0 OR EXISTS(SELECT 1 FROM scope))
        AND (p.mode<>'nearby' OR p.search_geom IS NOT NULL)
        AND (p.source='all' OR EXISTS(SELECT 1 FROM business.enterprise_catalogs c WHERE c.source=p.source)),
    'status',CASE WHEN NOT EXISTS(SELECT 1 FROM city) OR (p.area_id<>0 AND NOT EXISTS(SELECT 1 FROM scope))
        OR (p.mode='nearby' AND p.search_geom IS NULL) OR (p.source<>'all' AND NOT EXISTS(SELECT 1 FROM business.enterprise_catalogs c WHERE c.source=p.source))
        THEN 'invalid_scope'
        WHEN NOT EXISTS(SELECT 1 FROM business.enterprise_sources s WHERE p.source='all' OR s.source=p.source) THEN 'missing_data'
        WHEN NOT EXISTS(SELECT 1 FROM matches) THEN 'empty' ELSE 'ok' END,
    'message', CASE WHEN p.source<>'all' AND NOT EXISTS(SELECT 1 FROM business.enterprise_catalogs c WHERE c.source=p.source)
        THEN 'Danh mục không được đăng ký. Dùng list_enterprise_catalogs để tìm mã hợp lệ.'
        WHEN NOT EXISTS(SELECT 1 FROM city) OR (p.area_id<>0 AND NOT EXISTS(SELECT 1 FROM scope))
            THEN 'Kho doanh nghiệp chỉ bao phủ Đà Nẵng theo địa giới hiện tại; không suy ra số doanh nghiệp ở địa bàn ngoài phạm vi.'
        WHEN p.mode='nearby' AND p.search_geom IS NULL THEN 'Không tìm thấy đối tượng OSM làm mốc đang hoạt động trong phạm vi Đà Nẵng.'
        WHEN NOT EXISTS(SELECT 1 FROM business.enterprise_sources s WHERE p.source='all' OR s.source=p.source)
            THEN 'Danh mục chưa có hồ sơ nhập; không phải kết quả đếm bằng 0.' END,
    'source_scope',p.source,'industry_filter',p.industry,'query_filter',p.term,
    'source_label', CASE WHEN p.source='all' THEN 'Các danh mục đã nhập, hợp nhất theo doanh nghiệp'
        ELSE (SELECT c.label FROM business.enterprise_catalogs c WHERE c.source=p.source) END,
    'area_id',p.area_id,'area_name',coalesce((SELECT name FROM scope),(SELECT name FROM city)),'boundary_code',p.boundary_code,
    'matched_count',(SELECT count(*) FROM matches),
    'located_count',(SELECT count(*) FROM matches WHERE ward_id IS NOT NULL),
    'reference_location_count',(SELECT count(*) FROM matches WHERE ward_id IS NOT NULL
        AND (verification_status <> 'verified' OR location_accuracy <> 'verified_exact')),
    'mvp_location_count',(SELECT count(*) FROM matches WHERE ward_id IS NOT NULL
        AND location_accuracy = 'mvp_unverified_candidate'),
    'truncated',p.mode<>'statistics' AND (SELECT count(*) FROM matches)>p.row_limit,
    'group_limit',p.row_limit,
    'radius_m',CASE WHEN p.mode='nearby' THEN p.radius_m END,
    'anchor_feature_id',p.resolved_anchor_id,'anchor_name',p.anchor_name,'anchor_snapshot',p.anchor_snapshot,
    'distance_basis',CASE WHEN p.mode='nearby' AND p.anchor_feature_id>0 THEN 'minimum_distance_to_osm_geometry'
         WHEN p.mode='nearby' THEN 'point_to_point' END,
    'items',coalesce((SELECT jsonb_agg(to_jsonb(page) ORDER BY distance_m NULLS LAST,name,id) FROM page),'[]'::jsonb),
    'industry_groups',coalesce((SELECT jsonb_agg(to_jsonb(industries) ORDER BY enterprise_count DESC,industry_group) FROM industries),'[]'::jsonb),
    'wards',coalesce((SELECT jsonb_agg(to_jsonb(wards) ORDER BY enterprise_count DESC,ward_code) FROM wards),'[]'::jsonb)
)::text
FROM p;
