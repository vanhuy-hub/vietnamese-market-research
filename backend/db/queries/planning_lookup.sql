-- Point lookup uses original geometries, not the simplified viewport layer.
-- Polygon boundary matches are included, and overlaps are never collapsed.
-- name: PlanningLookupPointInDanang :one
SELECT EXISTS (
    SELECT 1
    FROM gis.admin_areas a
    JOIN gis.boundary_sets b ON b.id = a.boundary_set_id
    WHERE b.code = 'vn_admin_2025_34'
      AND a.admin_level = 1 AND a.code = '48' AND a.geom IS NOT NULL
      AND ST_Covers(a.geom, ST_SetSRID(ST_MakePoint(
          sqlc.arg(lon)::double precision, sqlc.arg(lat)::double precision), 4326))
) AS inside;

-- name: ListPlanningLookupLayers :many
SELECT jsonb_build_object(
    'layer_id', l.id,
    'kind', l.kind,
    'name', COALESCE(r.metadata->>'name', ''),
    'run_id', r.id,
    'captured_at', r.captured_at,
    'source_url', r.source_url,
    'expected_count', r.expected_count
)::text AS payload
FROM planning.layers l
LEFT JOIN planning.import_runs r ON r.id = (
    SELECT r2.id FROM planning.import_runs r2
    WHERE r2.layer_id = l.id
    ORDER BY r2.captured_at DESC, r2.id DESC LIMIT 1
)
WHERE l.id BETWEEN 3 AND 8
ORDER BY l.id;

-- name: ListPlanningLookupPointFeatures :many
WITH point AS (
    SELECT ST_SetSRID(ST_MakePoint(sqlc.arg(lon)::double precision,
                                  sqlc.arg(lat)::double precision),4326) AS geom
)
SELECT jsonb_build_object(
    'feature_id', f.id,
    'object_id', f.object_id,
    'layer_id', r.layer_id,
    'run_id', r.id,
    'category_code', COALESCE(f.properties->>(r.metadata #>> '{drawingInfo,renderer,field1}'), ''),
    'renderer_label', COALESCE((
        SELECT item->>'label'
        FROM jsonb_array_elements(
            CASE WHEN jsonb_typeof(r.metadata #> '{drawingInfo,renderer,uniqueValueInfos}') = 'array'
                 THEN r.metadata #> '{drawingInfo,renderer,uniqueValueInfos}'
                 ELSE '[]'::jsonb END
        ) AS entries(item)
        WHERE item->>'value' = f.properties->>(r.metadata #>> '{drawingInfo,renderer,field1}')
        LIMIT 1
    ), ''),
    'properties', jsonb_strip_nulls(jsonb_build_object(
        'TenLoaiDat', f.properties->'TenLoaiDat',
        'MaloaiPolygon', f.properties->'MaloaiPolygon',
        'MaLoaiPolygon', f.properties->'MaLoaiPolygon',
        'MoTa', f.properties->'MoTa',
        'Madoan', f.properties->'Madoan',
        'MaPhanKhu', f.properties->'MaPhanKhu',
        'OQuyHoach', f.properties->'OQuyHoach',
        'LoaiQH', f.properties->'LoaiQH',
        'TenKhuVuc', f.properties->'TenKhuVuc',
        'ChiGioiXD', f.properties->'ChiGioiXD',
        'TangCaoXD', f.properties->'TangCaoXD',
        'ChieuCaoTang', f.properties->'ChieuCaoTang',
        'CotNen', f.properties->'CotNen',
        'QDKhac', f.properties->'QDKhac',
        'MatDoXD', f.properties->'MatDoXD',
        'Tendoan', f.properties->'Tendoan',
        'TenPhanKhu', f.properties->'TenPhanKhu',
        'Quyetdinhphaply', f.properties->'Quyetdinhphaply',
        'QuyetDinhPhapLy', f.properties->'QuyetDinhPhapLy',
        'NamraQDphaply', f.properties->'NamraQDphaply',
        'NamRaQDPL', f.properties->'NamRaQDPL',
        'NamQH', f.properties->'NamQH',
        'TinhTrang', f.properties->'TinhTrang',
        'GhiChu', f.properties->'GhiChu'
    )),
    'on_boundary', NOT ST_Contains(f.geom, point.geom)
)::text AS payload
FROM planning.features f
JOIN planning.import_runs r ON r.id = f.run_id
CROSS JOIN point
WHERE f.run_id = sqlc.arg(run_id)::bigint
  AND r.layer_id BETWEEN 3 AND 8
  AND f.geometry_status = 'valid'
  AND GeometryType(f.geom) IN ('POLYGON', 'MULTIPOLYGON')
  AND f.geom && point.geom
  AND ST_Covers(f.geom, point.geom)
ORDER BY f.id
LIMIT sqlc.arg(result_limit)::integer;
