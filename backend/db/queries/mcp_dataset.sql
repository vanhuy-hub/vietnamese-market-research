-- name: QueryMCPSupportingIndustryDataset :one
WITH request AS (
    SELECT sqlc.arg(request_json)::text::jsonb AS j
), p AS (
    SELECT j->'metrics' AS metrics, j->'group_by' AS group_by,
           coalesce(j#>>'{filters,ward_code}', '') AS ward_code,
           coalesce(j#>>'{filters,industry}', '') AS industry,
           j->>'order_by' AS order_by,
           (j->>'limit')::integer AS row_limit
    FROM request
), matched AS (
    SELECT d.ward_code, d.ward_name, d.industry_group
    FROM p
    CROSS JOIN mcp_public.enterprise_directory AS d
    WHERE (p.ward_code = '' OR d.ward_code = p.ward_code)
      AND (
          p.industry = ''
          OR lower(d.industry_code) = lower(p.industry)
          OR strpos(
              lower(public.unaccent(concat_ws(' ', d.industry_group, d.industry_name))),
              lower(public.unaccent(p.industry))
          ) > 0
      )
), labelled AS (
    SELECT  m.ward_code,
           (CASE WHEN p.group_by ? 'ward'
                 THEN jsonb_build_object('ward_code', m.ward_code, 'ward_name', m.ward_name)
                 ELSE '{}'::jsonb END)
           ||
           (CASE WHEN p.group_by ? 'industry_group'
                 THEN jsonb_build_object('industry_group', m.industry_group)
                 ELSE '{}'::jsonb END) AS dimensions
    FROM p CROSS JOIN matched m
), grouped AS (
    SELECT dimensions, count(*) AS enterprise_count,
        count(*) FILTER (WHERE ward_code IS NOT NULL) AS mapped_count
    FROM labelled
    GROUP BY dimensions
), ranked AS (
    SELECT g.dimensions,
        (CASE WHEN p.metrics ? 'enterprise_count'
              THEN jsonb_build_object('enterprise_count', g.enterprise_count)
              ELSE '{}'::jsonb END)
        ||
        (CASE WHEN p.metrics ? 'mapped_count'
              THEN jsonb_build_object('mapped_count', g.mapped_count)
              ELSE '{}'::jsonb END) AS observations,
        CASE WHEN p.order_by = 'mapped_count' THEN g.mapped_count
             ELSE g.enterprise_count END AS sort_value
    FROM p CROSS JOIN grouped g
    ORDER BY sort_value DESC, g.dimensions
    LIMIT (SELECT row_limit FROM p)
)
SELECT jsonb_build_object(
    'dataset', 'danang_supporting_industries',
    'source', 'Danh mục doanh nghiệp công nghiệp hỗ trợ Đà Nẵng đã import',
    'scope_note', 'Không phải thống kê toàn thành phố. Phân nhóm xã/phường theo điểm bản đồ, gồm cả tọa độ tham khảo chưa xác minh; ward null nghĩa là chưa gắn điểm trong phạm vi.',
    'boundary_code', 'vn_admin_2025_34',
    'filters', jsonb_build_object('ward_code', nullif(p.ward_code, ''), 'industry', nullif(p.industry, '')),
    'group_by', coalesce(p.group_by, '[]'::jsonb),
    'metrics', p.metrics,
    'order_by', p.order_by,
    'matched_count',(SELECT count(*) FROM matched),
    'truncated', (SELECT count(*) FROM grouped) > p.row_limit,
    'rows', coalesce((SELECT jsonb_agg(r.dimensions || r.observations
                           ORDER BY r.sort_value DESC, r.dimensions) FROM ranked r), '[]'::jsonb)
)::text
FROM p;

-- name: QueryMCPWardIndicatorsDataset :one
WITH request AS (
    SELECT sqlc.arg(request_json)::text::jsonb AS j
),
p AS (
    SELECT
        j->'metrics' AS metrics,
        coalesce(j->'group_by', '[]'::jsonb) AS group_by,
        coalesce(j#>>'{filters,ward_code}', '') AS ward_code,
        (j#>>'{filters,min_population}')::double precision AS min_population,
        j->>'order_by' AS order_by,
        (j->>'limit')::integer AS row_limit
    FROM request
),
scoped AS (
    SELECT d.*
    FROM mcp_public.ward_indicators d
    CROSS JOIN p
    WHERE p.ward_code = '' OR d.ward_code = p.ward_code
),
matched AS (
    SELECT d.*
    FROM scoped d CROSS JOIN p
    WHERE p.min_population IS NULL
       OR d.population >= p.min_population
),
labelled AS (
    SELECT
        d.*,
        CASE WHEN p.group_by ? 'ward'
             THEN jsonb_build_object(
                 'ward_code', d.ward_code,
                 'ward_name', d.ward_name
             )
             ELSE '{}'::jsonb
        END AS dimensions
    FROM matched d CROSS JOIN p
),
grouped AS (
    SELECT
        dimensions,
        count(*) AS ward_count,
        count(population) AS population_coverage,
        count(population_density) AS density_coverage,
        count(area_km2) AS area_coverage,
        CASE WHEN count(population) = count(*)
             THEN SUM(population)
        END AS population,
        CASE WHEN count(*) = 1
             THEN MAX(population_density)
        END AS population_density,
        CASE WHEN count(area_km2) = count(*)
             THEN SUM(area_km2)
        END AS area_km2
    FROM labelled
    GROUP BY dimensions
),
ranked AS (
    SELECT
        g.dimensions ||
        jsonb_build_object('ward_count', g.ward_count) ||
        (CASE WHEN p.metrics ? 'population'
              THEN jsonb_build_object(
                  'population', g.population,
                  'population_coverage', g.population_coverage
              )
              ELSE '{}'::jsonb END) ||
        (CASE WHEN p.metrics ? 'population_density'
              THEN jsonb_build_object(
                  'population_density', g.population_density,
                  'density_coverage', g.density_coverage
              )
              ELSE '{}'::jsonb END) ||
        (CASE WHEN p.metrics ? 'area_km2'
              THEN jsonb_build_object(
                  'area_km2', g.area_km2,
                  'area_coverage', g.area_coverage
              )
              ELSE '{}'::jsonb END) AS row_data,
        CASE p.order_by
            WHEN 'population' THEN g.population
            WHEN 'population_density' THEN g.population_density
            WHEN 'area_km2' THEN g.area_km2
        END AS sort_value,
        g.dimensions
    FROM grouped g CROSS JOIN p
    ORDER BY sort_value DESC NULLS LAST, g.dimensions
    LIMIT (SELECT row_limit FROM p)
)
SELECT jsonb_build_object(
    'dataset', 'ward_indicators',
    'source', 'Bản đồ Đà Nẵng: dân số, mật độ; GIS địa giới: diện tích',
    'scope_note', 'Đà Nẵng, gồm xã/phường/đặc khu. Bản chụp chưa rõ kỳ thống kê; diện tích là thuộc tính địa giới. NULL nghĩa là chưa đủ dữ liệu; tổng chỉ tính khi tất cả dòng có giá trị.',
    'boundary_code', 'vn_admin_2025_34',
    'snapshot_label', (SELECT max(snapshot_label) FROM scoped),
    'filters', jsonb_build_object(
        'ward_code', nullif(p.ward_code, ''),
        'min_population', p.min_population
    ),
    'metrics', p.metrics,
    'group_by', p.group_by,
    'order_by', p.order_by,
    'matched_count', (SELECT count(*) FROM matched),
    'unknown_filter_count', (
        SELECT count(*) FROM scoped
        WHERE p.min_population IS NOT NULL AND population IS NULL
    ),
    'truncated', (SELECT count(*) FROM grouped) > p.row_limit,
    'rows', coalesce((
        SELECT jsonb_agg(row_data ORDER BY sort_value DESC NULLS LAST, dimensions)
        FROM ranked
    ), '[]'::jsonb)
)::text
FROM p;