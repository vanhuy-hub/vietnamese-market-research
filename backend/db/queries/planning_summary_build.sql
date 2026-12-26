-- name: ListPlanningSummaryTasks :one
WITH args AS (SELECT sqlc.arg(payload)::text::jsonb AS j)
SELECT COALESCE(jsonb_agg(jsonb_build_object(
    'area_id', a.area_id, 'area_code', a.area_code,
    'area_updated_at', a.area_updated_at, 'layer_id', l.layer_id, 'run_id', l.run_id,
    'fresh', s.area_id IS NOT NULL
) ORDER BY l.layer_id, a.admin_level, a.area_code), '[]'::jsonb)::text AS payload
FROM planning.current_danang_areas a
CROSS JOIN mcp_public.planning_layers l
CROSS JOIN args
LEFT JOIN planning.coverage_summaries s
    ON s.area_id = a.area_id AND s.run_id = l.run_id AND s.area_updated_at = a.area_updated_at
WHERE l.run_id IS NOT NULL
    AND a.geom IS NOT NULL AND NOT ST_IsEmpty(a.geom) AND ST_IsValid(a.geom)
    AND ((args.j->>'layer_id')::integer = -1 OR l.layer_id = (args.j->>'layer_id')::integer)
    AND ((args.j->>'area_id')::bigint = 0 OR a.area_id = (args.j->>'area_id')::bigint);

-- name: SavePlanningSummary :execrows
WITH args AS (SELECT sqlc.arg(payload)::text::jsonb AS j)
INSERT INTO planning.coverage_summaries (area_id, run_id, area_updated_at, payload)
SELECT a.area_id, r.id, a.area_updated_at, args.j->'summary'
FROM args
JOIN planning.current_danang_areas a ON a.area_id = (args.j->>'area_id')::bigint
JOIN planning.import_runs r ON r.id = (args.j->>'run_id')::bigint
WHERE a.area_updated_at = (args.j->>'area_updated_at')::timestamptz
  AND (args.j->'summary'->>'area_id')::bigint = a.area_id
  AND (args.j->'summary'->>'run_id')::bigint = r.id
ON CONFLICT (area_id, run_id) DO UPDATE
SET area_updated_at = EXCLUDED.area_updated_at,
    payload = EXCLUDED.payload,
    computed_at = now()
WHERE planning.coverage_summaries.area_updated_at <= EXCLUDED.area_updated_at;
