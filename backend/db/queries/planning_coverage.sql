-- Coverage uses full, original geometries from exactly one imported run.
-- Never use viewport-simplified geometries or source DienTich attributes.
-- Polygon unions avoid counting overlapping objects twice within a layer/type.
-- name: GetPlanningCoverage :one
WITH scope AS MATERIALIZED (
    SELECT a.id AS area_id, a.geom AS area_geom,
           ST_Area(a.geom::geography) / 1000000.0 AS area_km2
    FROM gis.admin_areas a
    JOIN gis.boundary_sets b ON b.id = a.boundary_set_id
    LEFT JOIN gis.admin_areas p
        ON p.id = a.parent_id AND p.boundary_set_id = a.boundary_set_id
    WHERE a.id = sqlc.arg(area_id)::bigint
      AND b.code = 'vn_admin_2025_34' AND a.geom IS NOT NULL
      AND ((a.admin_level = 1 AND a.code = '48')
        OR (a.admin_level = 3 AND p.admin_level = 1 AND p.code = '48'))
), selected_run AS MATERIALIZED (
    SELECT r.id AS run_id, r.layer_id, r.captured_at, r.source_url,
           r.expected_count, r.metadata,
           CASE WHEN r.layer_id BETWEEN 0 AND 2 THEN 1 ELSE 2 END AS geom_dimension,
           CASE WHEN r.layer_id BETWEEN 0 AND 2 THEN 2 ELSE 3 END AS extract_type
    FROM planning.import_runs r
    WHERE r.id = sqlc.arg(run_id)::bigint
), renderer_labels AS (
    SELECT entry->>'value' AS category_code,
           min(NULLIF(btrim(entry->>'label'), '')) AS category_label
    FROM selected_run r
    CROSS JOIN LATERAL jsonb_array_elements(
        CASE WHEN jsonb_typeof(r.metadata #> '{drawingInfo,renderer,uniqueValueInfos}') = 'array'
             THEN r.metadata #> '{drawingInfo,renderer,uniqueValueInfos}' ELSE '[]'::jsonb END
    ) AS entries(entry)
    GROUP BY entry->>'value'
), intersecting AS (
    SELECT f.id, f.geom AS original_geom, r.extract_type,
           r.layer_id,
           NULLIF(btrim(f.properties->>(r.metadata #>> '{drawingInfo,renderer,field1}')), '') AS source_code,
           NULLIF(btrim(f.properties->>'TenLoaiDat'), '') AS raw_land_name
    FROM planning.features f
    JOIN selected_run r ON r.run_id = f.run_id
    CROSS JOIN scope s
    WHERE f.geometry_status = 'valid'
      AND ST_Dimension(f.geom) = r.geom_dimension
      AND f.geom && s.area_geom
      AND ST_Intersects(f.geom, s.area_geom)
), clipped AS MATERIALIZED (
    SELECT i.id,
           CASE WHEN i.layer_id BETWEEN 4 AND 6 THEN
                COALESCE(i.source_code, 'raw:' || i.raw_land_name, '__unknown__')
                ELSE '__all__' END AS category_code,
           i.raw_land_name,
           -- Fully covered features need no expensive overlay. For crossing
           -- geometries use the administrative boundary's exact intersection.
           ST_CollectionExtract(
               CASE WHEN ST_Covers(s.area_geom, i.original_geom) THEN i.original_geom
                    ELSE ST_Intersection(i.original_geom, s.area_geom) END,
               i.extract_type
           ) AS geom
    FROM intersecting i CROSS JOIN scope s
), type_groups AS MATERIALIZED (
    SELECT c.category_code,
           min(c.raw_land_name)::text AS raw_land_name,
           count(*)::bigint AS feature_count,
           ST_Union(c.geom) FILTER (WHERE NOT ST_IsEmpty(c.geom)) AS geom
    FROM clipped c GROUP BY c.category_code
), layer_union AS MATERIALIZED (
    SELECT COALESCE(sum(g.feature_count), 0)::bigint AS feature_count,
           ST_Union(g.geom) FILTER (WHERE g.geom IS NOT NULL) AS geom
    FROM type_groups g
), metrics AS MATERIALIZED (
    SELECT u.feature_count,
           CASE WHEN r.layer_id BETWEEN 3 AND 8 THEN
                COALESCE(ST_Area(u.geom::geography) / 1000000.0, 0.0)
                ELSE NULL END::double precision AS coverage_area_km2,
           CASE WHEN r.layer_id BETWEEN 0 AND 2 THEN
                COALESCE(ST_Length(u.geom::geography) / 1000.0, 0.0)
                ELSE NULL END::double precision AS line_length_km
    FROM selected_run r CROSS JOIN layer_union u
), land_measures AS MATERIALIZED (
    SELECT g.category_code,
           COALESCE(l.category_label, g.raw_land_name,
                    CASE WHEN g.category_code = '__unknown__' THEN 'Chưa rõ loại đất' ELSE g.category_code END)::text AS label,
           g.feature_count,
           COALESCE(ST_Area(g.geom::geography) / 1000000.0, 0.0)::double precision AS area_km2
    FROM type_groups g
    CROSS JOIN selected_run r
    LEFT JOIN renderer_labels l ON l.category_code = g.category_code
    WHERE r.layer_id BETWEEN 4 AND 6
), run_quality AS MATERIALIZED (
    SELECT count(*) FILTER (WHERE f.geometry_status <> 'valid' OR
                       ST_Dimension(f.geom) IS DISTINCT FROM r.geom_dimension)::bigint AS unavailable,
           count(*)::bigint AS imported_count
    FROM selected_run r JOIN planning.features f ON f.run_id = r.run_id
)
SELECT jsonb_build_object(
    'area_id', s.area_id,
    'run_id', r.run_id,
    'layer_id', r.layer_id,
    'captured_at', r.captured_at,
    'source_url', r.source_url,
    'area_km2', s.area_km2,
    'feature_count', m.feature_count,
    'coverage_area_km2', m.coverage_area_km2,
    'coverage_pct', 100.0 * m.coverage_area_km2 / NULLIF(s.area_km2, 0.0),
    'line_length_km', m.line_length_km,
    'land_types', COALESCE((
        SELECT jsonb_agg(jsonb_build_object(
            'code', l.category_code, 'label', l.label,
            'feature_count', l.feature_count, 'area_km2', l.area_km2,
            'share_of_area_pct', COALESCE(100.0 * l.area_km2 / NULLIF(s.area_km2, 0.0), 0.0),
            'share_of_coverage_pct', COALESCE(100.0 * l.area_km2 / NULLIF(m.coverage_area_km2, 0.0), 0.0)
        ) ORDER BY l.area_km2 DESC, l.category_code)
        FROM land_measures l WHERE l.area_km2 > 0
    ), '[]'::jsonb),
    'status', CASE WHEN m.feature_count > 0 THEN 'ok' ELSE 'no_match' END,
    'note', CASE WHEN q.unavailable > 0 OR q.imported_count < r.expected_count THEN
        'Bản chụp có ' || (q.unavailable + GREATEST(r.expected_count - q.imported_count, 0))::text ||
        ' bản ghi thiếu, sai hình học hoặc không được nhập; không xác định được phạm vi của chúng. Thống kê chỉ dựa trên hình học hợp lệ đã lưu.'
        WHEN s.area_km2 <= 0 THEN 'Không tính được diện tích địa bàn.'
        ELSE NULL END
)::text AS payload
FROM scope s CROSS JOIN selected_run r CROSS JOIN metrics m CROSS JOIN run_quality q;
