-- name: GetProvinceBoundaryMap :one
SELECT jsonb_build_object(
    'type', 'FeatureCollection',
    'features', COALESCE(jsonb_agg(
        jsonb_build_object(
            'type', 'Feature',
            'id', area.id,
            'geometry', ST_AsGeoJSON(area.geom)::jsonb,
            'properties', jsonb_build_object(
                'code', area.code,
                'name', area.name,
                'full_name', COALESCE(NULLIF(area.source_properties->>'fullName', ''), area.name),
                'admin_type', area.admin_type
            )
        ) ORDER BY area.code
    ), '[]'::jsonb)
)::text AS layer_json
FROM gis.admin_areas AS area
WHERE area.boundary_set_id = sqlc.arg(boundary_set_id)::bigint
  AND area.admin_level = 1
  AND area.geom IS NOT NULL
  AND NOT ST_IsEmpty(area.geom);
