-- These queries run on the mcp_reader pool. Only approved views are referenced.
-- name: ListMCPPlanningLayers :one
SELECT jsonb_build_object(
    'status', 'ok', 'boundary_code', 'vn_admin_2025_34',
    'items', COALESCE(jsonb_agg(jsonb_build_object(
        'layer_id', l.layer_id, 'kind', l.kind, 'name', l.layer_name,
        'run_id', l.run_id, 'captured_at', l.captured_at, 'source_url', l.source_url,
        'status', CASE WHEN l.run_id IS NULL THEN 'not_imported' ELSE 'ok' END
    ) ORDER BY l.layer_id), '[]'::jsonb),
    'matched_count', count(*), 'truncated', false
)::text AS payload
FROM mcp_public.planning_layers l;

-- name: QueryMCPPlanningCoverage :one
WITH args AS (SELECT sqlc.arg(payload)::text::jsonb AS j),
scope AS (
    SELECT c.*
    FROM mcp_public.planning_coverage c CROSS JOIN args
    WHERE args.j->>'boundary_code' = 'vn_admin_2025_34'
      AND c.area_id = (args.j->>'area_id')::bigint
      AND c.layer_id = (args.j->>'layer_id')::smallint
)
SELECT COALESCE((
    SELECT jsonb_build_object(
        'status', s.status, 'boundary_code', 'vn_admin_2025_34',
        'area_id', s.area_id, 'area_name', s.area_name, 'area_code', s.area_code,
        'layer_id', s.layer_id, 'run_id', s.run_id,
        'captured_at', s.captured_at, 'source_url', s.source_url,
        'items', jsonb_build_array(to_jsonb(s) - 'payload'),
        'matched_count', 1, 'truncated', false,
        'message', CASE WHEN s.status = 'missing_summary' THEN 'Chưa tạo thống kê cho bản chụp và địa giới hiện hành.'
                        WHEN s.status = 'not_imported' THEN 'Lớp này chưa được nhập.'
                        WHEN s.status = 'no_geometry' THEN 'Địa bàn thiếu hình học hợp lệ; không thể xác định độ phủ, không phải kết luận không có quy hoạch.'
                        ELSE s.note END
    ) FROM scope s
), jsonb_build_object('status','invalid_scope','items','[]'::jsonb,
    'matched_count',0,'truncated',false,'message','Địa bàn/lớp không thuộc phạm vi hỗ trợ.'))::text AS payload;

-- name: QueryMCPPlanningProjects :one
WITH args AS (SELECT sqlc.arg(payload)::text::jsonb AS j),
scope AS MATERIALIZED (
    SELECT c.area_id, c.area_name, c.area_code, c.layer_id, c.run_id,
           c.captured_at, c.source_url, c.status
    FROM mcp_public.planning_coverage c CROSS JOIN args
    WHERE args.j->>'boundary_code' = 'vn_admin_2025_34'
      AND c.area_id = (args.j->>'area_id')::bigint
      AND c.layer_id = (args.j->>'layer_id')::smallint AND c.layer_id IN (7,8)
),
matches AS MATERIALIZED (
    SELECT p.*
    FROM mcp_public.planning_projects p JOIN scope s
        ON s.area_id = p.area_id AND s.layer_id = p.layer_id AND s.run_id = p.run_id
    CROSS JOIN args
    WHERE COALESCE(NULLIF(btrim(args.j->>'query'), ''), '') = ''
       OR strpos(lower(public.unaccent(COALESCE(p.project_name,''))), lower(public.unaccent(btrim(args.j->>'query')))) > 0
       OR strpos(lower(public.unaccent(COALESCE(p.decision_number,''))), lower(public.unaccent(btrim(args.j->>'query')))) > 0
),
bounded AS (
    SELECT m.* FROM matches m ORDER BY project_name NULLS LAST, feature_id
    LIMIT (SELECT LEAST(30, GREATEST(1, COALESCE((j->>'limit')::int, 10))) FROM args)
),
counts AS (SELECT count(*) AS n FROM matches),
results AS (
    SELECT COALESCE(jsonb_agg(to_jsonb(b) ORDER BY project_name NULLS LAST, feature_id), '[]'::jsonb) AS items,
           count(*) AS n FROM bounded b
)
SELECT COALESCE((
    SELECT jsonb_build_object(
        'status', CASE WHEN s.status IN ('not_imported','no_geometry') THEN s.status
                       WHEN c.n = 0 THEN 'no_match' ELSE 'ok' END,
        'boundary_code', 'vn_admin_2025_34', 'area_id', s.area_id,
        'area_code', s.area_code, 'area_name', s.area_name, 'layer_id', s.layer_id,
        'run_id', s.run_id, 'source_url', s.source_url, 'captured_at', s.captured_at,
        'items', r.items, 'matched_count', c.n, 'truncated', c.n > r.n,
        'message', 'Chỉ đồ án có hình học hợp lệ giao địa bàn trong bản chụp; kết quả không xác nhận hiệu lực pháp lý.'
    ) FROM scope s CROSS JOIN counts c CROSS JOIN results r
), jsonb_build_object('status','invalid_scope','items','[]'::jsonb,
    'matched_count',0,'truncated',false,'message','Địa bàn/lớp không thuộc phạm vi hỗ trợ.'))::text AS payload;
