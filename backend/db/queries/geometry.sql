-- name: SearchAdminAreas :many
WITH search_input AS (
    SELECT
        lower(
            public.unaccent(
                sqlc.arg(search_name)::text
            )
        ) AS normalized_name
)
SELECT
    area.id,
    area.code,
    area.name,

    COALESCE(
        area.source_properties->>'fullName',
        area.name
    )::text AS full_name,

    area.admin_level,
    area.admin_type,

    parent.id AS parent_id,
    parent.code AS parent_code,
    parent.name AS parent_name

FROM gis.admin_areas AS area

JOIN gis.boundary_sets AS boundary_set
    ON boundary_set.id = area.boundary_set_id
   AND boundary_set.id = sqlc.arg(boundary_set_id)::bigint

LEFT JOIN gis.admin_areas AS parent
    ON parent.id = area.parent_id

CROSS JOIN search_input

WHERE
    area.admin_level IN (1, 3)
    AND (
        lower(public.unaccent(area.name))
            LIKE '%' || search_input.normalized_name || '%'

        OR lower(
            public.unaccent(
                COALESCE(
                    area.source_properties->>'fullName',
                    ''
                )
            )
        ) LIKE '%' || search_input.normalized_name || '%'

        OR  lower(public.unaccent(parent.name))
            LIKE '%' || search_input.normalized_name || '%'
    )

ORDER BY
    CASE
        WHEN lower(public.unaccent(area.name))
            = search_input.normalized_name
            THEN 0

        WHEN lower(public.unaccent(area.name))
            LIKE search_input.normalized_name || '%'
            THEN 1

        ELSE 2
    END,
    area.admin_level,
    area.name

LIMIT sqlc.arg(result_limit)::integer
OFFSET sqlc.arg(result_offset)::integer ;


-- name: GetAdminAreaByID :one
SELECT
    area.id,
    area.code,
    area.name,

    COALESCE(
        area.source_properties->>'fullName',
        area.name
    )::text AS full_name,

    area.admin_level,
    area.admin_type,

    parent.id AS parent_id,
    parent.code AS parent_code,
    parent.name AS parent_name,

    boundary_set.id AS boundary_set_id,
    boundary_set.code AS boundary_code,
    boundary_set.name AS boundary_name,

    ST_X(
        ST_PointOnSurface(area.geom)
    )::double precision AS center_lng,

    ST_Y(
        ST_PointOnSurface(area.geom)
    )::double precision AS center_lat,

    ST_XMin(
        area.geom::box3d
    )::double precision AS min_lng,

    ST_YMin(
        area.geom::box3d
    )::double precision AS min_lat,

    ST_XMax(
        area.geom::box3d
    )::double precision AS max_lng,

    ST_YMax(
        area.geom::box3d
    )::double precision AS max_lat,

    ST_AsGeoJSON(area.geom)::text AS geometry_json

FROM gis.admin_areas AS area

JOIN gis.boundary_sets AS boundary_set
    ON boundary_set.id = area.boundary_set_id
   AND boundary_set.id = sqlc.arg(boundary_set_id)::bigint

LEFT JOIN gis.admin_areas AS parent
    ON parent.id = area.parent_id

WHERE area.id = sqlc.arg(id)::bigint
  AND area.geom IS NOT NULL;

-- ============================================================
-- Geography directory APIs
--
-- Input:
--   province_code: mã tỉnh 2 chữ số.
--   ward_code: mã xã/phường 5 chữ số.
--
-- Output:
--   Danh sách chỉ trả metadata nhẹ.
--   Endpoint detail mới tạo GeoJSON từ PostGIS.
--
-- Logic lõi:
--   Handler truyền boundary_code; service resolve thành boundary_set_id.
--   Query chỉ đọc đúng boundary set đó để mỗi người dùng có thể chọn
--   phiên bản địa giới độc lập.
-- ============================================================

-- name: GetGeographySummaryByBoundarySet :one
SELECT
    COUNT(*) FILTER (
        WHERE area.admin_level = 1
    )::bigint AS province_count,

    COUNT(*) FILTER (
        WHERE area.admin_level = 3
          AND area.admin_type = 'commune'
    )::bigint AS commune_count,

    COUNT(*) FILTER (
        WHERE area.admin_level = 3
          AND area.admin_type = 'ward'
    )::bigint AS ward_count,

    COUNT(*) FILTER (
        WHERE area.admin_level = 3
          AND area.admin_type = 'special_zone'
    )::bigint AS special_zone_count,

    COUNT(*)::bigint AS total_area_count

FROM gis.admin_areas AS area

JOIN gis.boundary_sets AS boundary_set
    ON boundary_set.id = area.boundary_set_id
   AND boundary_set.id = sqlc.arg(boundary_set_id)::bigint

WHERE area.admin_level IN (1, 3);


-- name: ListProvincesByBoundarySet :many
SELECT
    province.id,
    province.code,
    province.name,

    COALESCE(
        province.source_properties->>'fullName',
        province.name
    )::text AS full_name,

    province.admin_level,
    province.admin_type,

    COALESCE(
        province.area_km2,
        0::numeric
    )::double precision AS area_km2,

    COALESCE(
        NULLIF(
            province.source_properties->>'postalCodePrefix',
            ''
        ),
        ''
    )::text AS postal_code_prefix,

    child_counts.commune_count,
    child_counts.ward_count,
    child_counts.township_count,
    child_counts.special_zone_count,
    child_counts.total_children

FROM gis.admin_areas AS province

JOIN gis.boundary_sets AS boundary_set
    ON boundary_set.id = province.boundary_set_id
   AND boundary_set.id = sqlc.arg(boundary_set_id)::bigint

CROSS JOIN LATERAL (
    SELECT
        COUNT(*) FILTER (
            WHERE child.admin_type = 'commune'
        )::bigint AS commune_count,

        COUNT(*) FILTER (
            WHERE child.admin_type = 'ward'
        )::bigint AS ward_count,

        COUNT(*) FILTER (
            WHERE child.admin_type = 'township'
        )::bigint AS township_count,

        COUNT(*) FILTER (
            WHERE child.admin_type = 'special_zone'
        )::bigint AS special_zone_count,

        COUNT(*)::bigint AS total_children

    FROM (
        -- The 34-province dataset attaches level 3 directly to the province.
        SELECT direct_child.admin_type
        FROM gis.admin_areas AS direct_child
        WHERE direct_child.parent_id = province.id
          AND direct_child.boundary_set_id = province.boundary_set_id
          AND direct_child.admin_level = 3
        UNION ALL
        -- The legacy hierarchy is province -> district -> commune-level unit.
        SELECT district_child.admin_type
        FROM gis.admin_areas AS district
        JOIN gis.admin_areas AS district_child
          ON district_child.parent_id = district.id
         AND district_child.boundary_set_id = district.boundary_set_id
         AND district_child.admin_level = 3
        WHERE district.parent_id = province.id
          AND district.boundary_set_id = province.boundary_set_id
          AND district.admin_level = 2
    ) AS child
) AS child_counts

WHERE province.admin_level = 1

ORDER BY province.code;


-- name: GetProvinceByBoundarySetAndCode :one
SELECT
    province.id,
    province.code,
    province.name,

    COALESCE(
        province.source_properties->>'fullName',
        province.name
    )::text AS full_name,

    province.admin_level,
    province.admin_type,

    COALESCE(
        province.area_km2,
        0::numeric
    )::double precision AS area_km2,

    COALESCE(
        NULLIF(
            province.source_properties->>'postalCodePrefix',
            ''
        ),
        ''
    )::text AS postal_code_prefix,

    child_counts.commune_count,
    child_counts.ward_count,
    child_counts.township_count,
    child_counts.special_zone_count,
    child_counts.total_children,

    boundary_set.id AS boundary_set_id,
    boundary_set.code AS boundary_code,
    boundary_set.name AS boundary_name,

    ST_X(
        ST_PointOnSurface(province.geom)
    )::double precision AS center_lng,

    ST_Y(
        ST_PointOnSurface(province.geom)
    )::double precision AS center_lat,

    ST_XMin(province.geom::box3d)::double precision AS min_lng,
    ST_YMin(province.geom::box3d)::double precision AS min_lat,
    ST_XMax(province.geom::box3d)::double precision AS max_lng,
    ST_YMax(province.geom::box3d)::double precision AS max_lat,

    ST_AsGeoJSON(province.geom)::text AS geometry_json

FROM gis.admin_areas AS province

JOIN gis.boundary_sets AS boundary_set
    ON boundary_set.id = province.boundary_set_id
   AND boundary_set.id = sqlc.arg(boundary_set_id)::bigint

CROSS JOIN LATERAL (
    SELECT
        COUNT(*) FILTER (
            WHERE child.admin_type = 'commune'
        )::bigint AS commune_count,

        COUNT(*) FILTER (
            WHERE child.admin_type = 'ward'
        )::bigint AS ward_count,

        COUNT(*) FILTER (
            WHERE child.admin_type = 'township'
        )::bigint AS township_count,

        COUNT(*) FILTER (
            WHERE child.admin_type = 'special_zone'
        )::bigint AS special_zone_count,

        COUNT(*)::bigint AS total_children

    FROM (
        -- The 34-province dataset attaches level 3 directly to the province.
        SELECT direct_child.admin_type
        FROM gis.admin_areas AS direct_child
        WHERE direct_child.parent_id = province.id
          AND direct_child.boundary_set_id = province.boundary_set_id
          AND direct_child.admin_level = 3
        UNION ALL
        -- The legacy hierarchy is province -> district -> commune-level unit.
        SELECT district_child.admin_type
        FROM gis.admin_areas AS district
        JOIN gis.admin_areas AS district_child
          ON district_child.parent_id = district.id
         AND district_child.boundary_set_id = district.boundary_set_id
         AND district_child.admin_level = 3
        WHERE district.parent_id = province.id
          AND district.boundary_set_id = province.boundary_set_id
          AND district.admin_level = 2
    ) AS child
) AS child_counts

WHERE province.admin_level = 1
  AND province.code = sqlc.arg(province_code)::text
  AND province.geom IS NOT NULL;


-- name: ProvinceExistsInBoundarySet :one
SELECT EXISTS (
    SELECT 1

    FROM gis.admin_areas AS province

    JOIN gis.boundary_sets AS boundary_set
        ON boundary_set.id = province.boundary_set_id
       AND boundary_set.id = sqlc.arg(boundary_set_id)::bigint

    WHERE province.admin_level = 1
      AND province.code = sqlc.arg(province_code)::text
) AS province_exists;


-- name: ListWardsByBoundarySetAndProvinceCode :many
WITH peer_ids AS (
    SELECT w.id
    FROM gis.admin_areas w
    JOIN gis.admin_areas p ON p.id = w.parent_id AND p.boundary_set_id = w.boundary_set_id
    JOIN gis.admin_areas province
      ON province.id = CASE WHEN p.admin_level = 2 THEN p.parent_id ELSE p.id END
     AND province.boundary_set_id = w.boundary_set_id AND province.admin_level = 1
    WHERE w.boundary_set_id = sqlc.arg(boundary_set_id)::bigint
      AND w.admin_level = 3 AND province.code = sqlc.arg(province_code)::text
),
-- Chọn đúng một bản chụp đã lên Gold cho cả tỉnh; không trộn các lần nhập.
snapshot_run AS (
    SELECT run.id, run.metadata
    FROM silver.import_runs run
    JOIN gis.boundary_sets bs ON bs.id = sqlc.arg(boundary_set_id)::bigint
    WHERE sqlc.arg(province_code)::text = '48'
      AND bs.code = 'vn_admin_2025_34'
      AND run.status = 'completed'
      AND run.metadata->>'boundary_code' = bs.code
      AND run.metadata->>'period_basis' = 'capture_date'
      AND run.metadata->>'source_page' = 'https://bando.danang.gov.vn/'
      AND EXISTS (
          SELECT 1 FROM silver.observations obs
          JOIN gold.indicator_values fact ON fact.source_observation_id = obs.id
          JOIN catalog.indicators ind ON ind.id = fact.indicator_id
          JOIN peer_ids peer ON peer.id = fact.admin_area_id
          WHERE obs.import_run_id = run.id AND fact.geography_status = 'resolved'
            AND ind.code IN ('danang_map_ward_population', 'danang_map_ward_population_density')
      )
    ORDER BY run.metadata->>'processed_at_utc' DESC NULLS LAST, run.id DESC
    LIMIT 1
),
snapshot_metrics AS (
    SELECT fact.admin_area_id,
           ('snapshot:' || ind.code)::text AS metric_key,
           CASE WHEN ind.code = 'danang_map_ward_population' THEN 'Dân số' ELSE 'Mật độ dân số' END AS metric_name,
           fact.unit, ('snapshot:' || run.id::text)::text AS period_key,
           ('Bản chụp ' || COALESCE(run.metadata->>'snapshot_year', '?'))::text AS period_label,
           'Bản đồ Đà Nẵng (chưa rõ kỳ thống kê)'::text AS source_name,
           MAX(fact.value) AS value
    FROM snapshot_run run
    JOIN silver.observations obs ON obs.import_run_id = run.id
    JOIN gold.indicator_values fact ON fact.source_observation_id = obs.id
    JOIN catalog.indicators ind ON ind.id = fact.indicator_id
    JOIN peer_ids peer ON peer.id = fact.admin_area_id
    WHERE fact.geography_status = 'resolved'
      AND ind.code IN ('danang_map_ward_population', 'danang_map_ward_population_density')
    GROUP BY fact.admin_area_id, ind.code, fact.unit, run.id, run.metadata
    HAVING COUNT(*) = 1
),
-- Chỉ thêm giá trị tổng hợp theo năm, cùng chỉ tiêu/đơn vị/dataset.
-- Không dùng số liệu quy đổi, các chiều chi tiết hoặc dữ liệu cấp tỉnh.
annual_metrics AS (
    SELECT DISTINCT ON (c.admin_area_id, c.indicator_id, c.dataset_id, c.unit, c.period_year)
           c.admin_area_id,
           ('annual:' || ind.code || ':' || c.dataset_id::text || ':' || c.unit)::text AS metric_key,
           ind.name AS metric_name, c.unit,
           c.period_year::text AS period_key,
           ('Năm ' || c.period_year::text)::text AS period_label,
           (c.source_name || ' · ' || c.source_database || '/' || c.source_table)::text AS source_name,
           c.value
    FROM gold.market_indicator_candidates c
    JOIN peer_ids peer ON peer.id = c.admin_area_id
    JOIN catalog.indicators ind ON ind.id = c.indicator_id
    WHERE c.data_origin = 'direct' AND c.dataset_id IS NOT NULL
      AND c.extra_dimensions = '{}'::jsonb
    ORDER BY c.admin_area_id, c.indicator_id, c.dataset_id, c.unit, c.period_year,
             c.source_updated_at DESC NULLS LAST, c.id DESC
),
metrics_by_ward AS (
    SELECT admin_area_id, jsonb_agg(jsonb_build_object(
        'metric_key', metric_key, 'metric_name', metric_name, 'unit', unit,
        'period_key', period_key, 'period_label', period_label,
        'source_name', source_name, 'value', value
    ) ORDER BY metric_key, period_key) AS metrics
    FROM (SELECT * FROM snapshot_metrics UNION ALL SELECT * FROM annual_metrics) AS combined
    GROUP BY admin_area_id
)
SELECT
    ward.id,
    ward.code,
    ward.name,

    COALESCE(
        ward.source_properties->>'fullName',
        ward.name
    )::text AS full_name,

    ward.admin_level,
    ward.admin_type,

    province.id AS parent_id,
    province.code AS parent_code,
    province.name AS parent_name,

    COALESCE(
        ward.area_km2,
        0::numeric
    )::double precision AS area_km2,

    COALESCE(
        NULLIF(
            ward.source_properties->>'postalCode',
            ''
        ),
        ''
    )::text AS postal_code,
    COALESCE(metrics_by_ward.metrics, '[]'::jsonb)::text AS comparison_metrics_json

FROM gis.admin_areas AS ward

JOIN gis.admin_areas AS administrative_parent
    ON administrative_parent.id = ward.parent_id
   AND administrative_parent.boundary_set_id = ward.boundary_set_id
JOIN gis.admin_areas AS province
    ON province.id = CASE WHEN administrative_parent.admin_level = 2
                          THEN administrative_parent.parent_id ELSE administrative_parent.id END
   AND province.boundary_set_id = ward.boundary_set_id
   AND province.admin_level = 1

JOIN gis.boundary_sets AS boundary_set
    ON boundary_set.id = province.boundary_set_id
   AND boundary_set.id = sqlc.arg(boundary_set_id)::bigint

LEFT JOIN metrics_by_ward ON metrics_by_ward.admin_area_id = ward.id

WHERE ward.admin_level = 3
  AND province.code = sqlc.arg(province_code)::text

ORDER BY ward.name, ward.code;


-- name: ListWardBoundariesByBoundarySetAndProvinceCode :many
-- Trả geometry của toàn bộ xã/phường thuộc một tỉnh trong một request để
-- frontend vẽ lớp hành chính có thể tương tác. Query tách khỏi danh sách nhẹ
-- phía trên nhằm tránh làm tăng payload của WardList.
SELECT
    ward.id,
    ward.code,
    ward.name,

    COALESCE(
        ward.source_properties->>'fullName',
        ward.name
    )::text AS full_name,

    ward.admin_type,
    ST_AsGeoJSON(ward.geom)::text AS geometry_json

FROM gis.admin_areas AS ward

JOIN gis.admin_areas AS administrative_parent
    ON administrative_parent.id = ward.parent_id
   AND administrative_parent.boundary_set_id = ward.boundary_set_id
JOIN gis.admin_areas AS province
    ON province.id = CASE WHEN administrative_parent.admin_level = 2
                          THEN administrative_parent.parent_id ELSE administrative_parent.id END
   AND province.boundary_set_id = ward.boundary_set_id
   AND province.admin_level = 1

WHERE ward.boundary_set_id = sqlc.arg(boundary_set_id)::bigint
  AND ward.admin_level = 3
  AND province.code = sqlc.arg(province_code)::text
  AND ward.geom IS NOT NULL

ORDER BY ward.name, ward.code;


-- name: GetWardByBoundarySetProvinceAndCode :one
SELECT
    ward.id,
    ward.code,
    ward.name,

    COALESCE(
        ward.source_properties->>'fullName',
        ward.name
    )::text AS full_name,

    ward.admin_level,
    ward.admin_type,

    province.id AS parent_id,
    province.code AS parent_code,
    province.name AS parent_name,

    COALESCE(
        ward.area_km2,
        0::numeric
    )::double precision AS area_km2,

    COALESCE(
        NULLIF(
            ward.source_properties->>'postalCode',
            ''
        ),
        ''
    )::text AS postal_code,

    boundary_set.id AS boundary_set_id,
    boundary_set.code AS boundary_code,
    boundary_set.name AS boundary_name,

    COALESCE(ST_X(ST_PointOnSurface(ward.geom)), 0)::double precision AS center_lng,

    COALESCE(ST_Y(ST_PointOnSurface(ward.geom)), 0)::double precision AS center_lat,

    COALESCE(ST_XMin(ward.geom::box3d), 0)::double precision AS min_lng,
    COALESCE(ST_YMin(ward.geom::box3d), 0)::double precision AS min_lat,
    COALESCE(ST_XMax(ward.geom::box3d), 0)::double precision AS max_lng,
    COALESCE(ST_YMax(ward.geom::box3d), 0)::double precision AS max_lat,

    COALESCE(ST_AsGeoJSON(ward.geom), 'null')::text AS geometry_json,

    -- Hai chỉ tiêu phải đến từ cùng một bản chụp, kể cả khi giá trị là NULL.
    COALESCE((
        SELECT jsonb_build_object(
            'population', MAX(fact.value) FILTER (WHERE indicator.code = 'danang_map_ward_population'),
            'density_per_km2', MAX(fact.value) FILTER (WHERE indicator.code = 'danang_map_ward_population_density'),
            'snapshot_year', run.metadata->'snapshot_year'
        )
        FROM gold.indicator_values AS fact
        JOIN catalog.indicators AS indicator ON indicator.id = fact.indicator_id
        JOIN silver.observations AS observation ON observation.id = fact.source_observation_id
        JOIN silver.import_runs AS run ON run.id = observation.import_run_id
        WHERE fact.admin_area_id = ward.id
          AND fact.geography_status = 'resolved'
          AND province.code = '48'
          AND boundary_set.code = 'vn_admin_2025_34'
          AND run.status = 'completed'
          AND run.metadata->>'boundary_code' = boundary_set.code
          AND run.metadata->>'period_basis' = 'capture_date'
          AND run.metadata->>'source_page' = 'https://bando.danang.gov.vn/'
          AND indicator.code IN ('danang_map_ward_population', 'danang_map_ward_population_density')
        GROUP BY run.id
        HAVING COUNT(*) = 2 AND COUNT(DISTINCT indicator.code) = 2
        ORDER BY run.metadata->>'processed_at_utc' DESC NULLS LAST, run.id DESC
        LIMIT 1
    ), 'null'::jsonb)::text AS population_snapshot_json

FROM gis.admin_areas AS ward

JOIN gis.admin_areas AS administrative_parent
    ON administrative_parent.id = ward.parent_id
   AND administrative_parent.boundary_set_id = ward.boundary_set_id
JOIN gis.admin_areas AS province
    ON province.id = CASE WHEN administrative_parent.admin_level = 2
                          THEN administrative_parent.parent_id ELSE administrative_parent.id END
   AND province.boundary_set_id = ward.boundary_set_id
   AND province.admin_level = 1

JOIN gis.boundary_sets AS boundary_set
    ON boundary_set.id = province.boundary_set_id
   AND boundary_set.id = sqlc.arg(boundary_set_id)::bigint

WHERE ward.admin_level = 3
  AND province.code = sqlc.arg(province_code)::text
  AND ward.code = sqlc.arg(ward_code)::text;


-- ============================================================
-- Boundary set selection APIs
--
-- ResolveBoundarySet dùng boundary_code do frontend gửi. Chuỗi rỗng
-- có nghĩa là dùng boundary set mặc định đang active.
-- ============================================================

-- name: ResolveBoundarySet :one
SELECT
    id,
    code,
    name,
    is_active
FROM gis.boundary_sets
WHERE
    (
        NULLIF(btrim(sqlc.arg(boundary_code)::text), '') IS NULL
        AND is_active = true
    )
    OR code = NULLIF(
        btrim(sqlc.arg(boundary_code)::text),
        ''
    )
LIMIT 1;


-- name: ListBoundarySets :many
WITH area_counts AS (
    SELECT
        boundary_set_id,
        COUNT(*) FILTER (
            WHERE admin_level = 1
        )::bigint AS province_count,
        COUNT(*) FILTER (
            WHERE admin_level > 1
        )::bigint AS child_area_count,
        COUNT(*)::bigint AS total_area_count
    FROM gis.admin_areas
    GROUP BY boundary_set_id
)
SELECT
    boundary_set.id,
    boundary_set.code,
    boundary_set.name,
    boundary_set.source_name,
    COALESCE(boundary_set.source_url, '')::text AS source_url,
    COALESCE(
        to_char(boundary_set.effective_from, 'YYYY-MM-DD'),
        ''
    )::text AS effective_from,
    COALESCE(
        to_char(boundary_set.effective_to, 'YYYY-MM-DD'),
        ''
    )::text AS effective_to,
    boundary_set.srid,
    boundary_set.is_active,
    COALESCE(area_counts.province_count, 0)::bigint AS province_count,
    COALESCE(area_counts.child_area_count, 0)::bigint AS child_area_count,
    COALESCE(area_counts.total_area_count, 0)::bigint AS total_area_count
FROM gis.boundary_periods AS boundary_set
LEFT JOIN area_counts
    ON area_counts.boundary_set_id = boundary_set.id
ORDER BY
    boundary_set.effective_from DESC NULLS LAST,
    boundary_set.id DESC;
