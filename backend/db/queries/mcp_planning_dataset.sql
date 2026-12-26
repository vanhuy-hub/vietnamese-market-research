-- name: QueryMCPPlanningLandUseDataset :one
WITH request AS (
    SELECT sqlc.arg(request_json)::text::jsonb AS j
), p AS (
    SELECT (j#>>'{filters,layer_id}')::smallint AS layer_id,
        coalesce(j#>>'{filters,ward_code}', '') AS ward_code,
        coalesce(j#>>'{filters,land_type_code}', '') AS land_type_code,
        coalesce(j#>>'{filters,land_type_name}', '') AS land_type_name,
        j->'metrics' AS metrics, coalesce(j->'group_by', '[]'::jsonb) AS group_by,
        j->>'order_by' AS order_by, (j->>'limit')::integer AS row_limit
    FROM request
), scoped AS (
    SELECT c.* FROM p CROSS JOIN mcp_public.planning_coverage c
    WHERE c.layer_id=p.layer_id AND (
        (p.ward_code<>'' AND c.admin_level=3 AND c.area_code=p.ward_code)
        OR (p.ward_code='' AND ((p.group_by ? 'ward' AND c.admin_level=3)
                  OR (NOT (p.group_by ? 'ward') AND c.admin_level=1)))
    )
), matched AS (
    SELECT c.area_code,c.area_name,c.admin_level,c.coverage_pct,
        land.item->>'code' AS land_type_code, land.item->>'label' AS land_type_name,
        (land.item->>'area_km2')::double precision AS land_area_km2,
        (land.item->>'share_of_area_pct')::double precision AS land_share_pct,
        (land.item->>'share_of_coverage_pct')::double precision AS land_coverage_share_pct,
        (land.item->>'feature_count')::bigint AS feature_count
    FROM p CROSS JOIN scoped c
    CROSS JOIN LATERAL jsonb_array_elements(c.land_types) AS land(item)
    WHERE c.status='ok'
      AND (land.item->>'area_km2')::double precision > 0
      AND (p.land_type_code='' OR land.item->>'code'=p.land_type_code)
      AND (p.land_type_name='' OR strpos(lower(public.unaccent(land.item->>'label')),lower(public.unaccent(p.land_type_name)))>0)
), ranked AS (
    SELECT jsonb_build_object('area_code',m.area_code,'area_name',m.area_name,
                'coverage_pct',m.coverage_pct,'land_type_code',m.land_type_code,'land_type_name',m.land_type_name)
        || CASE WHEN m.admin_level=3 THEN jsonb_build_object('ward_code',m.area_code,'ward_name',m.area_name) ELSE '{}'::jsonb END
        || CASE WHEN p.metrics ? 'land_area_km2' THEN jsonb_build_object('land_area_km2',m.land_area_km2) ELSE '{}'::jsonb END
        || CASE WHEN p.metrics ? 'land_share_pct' THEN jsonb_build_object('land_share_pct',m.land_share_pct) ELSE '{}'::jsonb END
        || CASE WHEN p.metrics ? 'land_coverage_share_pct' THEN jsonb_build_object('land_coverage_share_pct',m.land_coverage_share_pct) ELSE '{}'::jsonb END
        || CASE WHEN p.metrics ? 'feature_count' THEN jsonb_build_object('feature_count',m.feature_count) ELSE '{}'::jsonb END
        AS row_data,
        CASE p.order_by WHEN 'land_area_km2' THEN m.land_area_km2
            WHEN 'land_share_pct' THEN m.land_share_pct
            WHEN 'land_coverage_share_pct' THEN m.land_coverage_share_pct
            WHEN 'feature_count' THEN m.feature_count::double precision END AS sort_value,
        m.area_code,m.land_type_code
    FROM p CROSS JOIN matched m
    ORDER BY sort_value DESC NULLS LAST,m.area_code,m.land_type_code
    LIMIT (SELECT row_limit FROM p)
), quality AS (
    SELECT count(*) AS scope_count,
        count(*) FILTER (WHERE status IN ('ok','no_match')) AS available_count,
        count(*) FILTER (WHERE status NOT IN ('ok','no_match')) AS unknown_count,
        count(*) FILTER (WHERE status='no_match') AS no_match_count,
        count(*) FILTER (WHERE status IN ('ok','no_match') AND note IS NOT NULL) AS quality_note_count,
        max(run_id) AS run_id,max(captured_at) AS captured_at,max(source_url) AS source_url
    FROM scoped
)
SELECT jsonb_build_object(
    'dataset','planning_land_use','boundary_code','vn_admin_2025_34','layer_id',p.layer_id,
    'source','Bản đồ quy hoạch xây dựng Đà Nẵng, bản chụp đã nhập',
    'source_url',q.source_url,'run_id',q.run_id,'snapshot_label',q.captured_at,
    'scope_note','Diện tích theo hình học cắt trong địa bàn và hợp theo từng mã đất, không cộng loại đất/lớp/địa bàn chồng lặp. land_share_pct theo diện tích địa giới, land_coverage_share_pct theo phần phủ quy hoạch. Không có dòng không đồng nghĩa diện tích bằng 0. Chỉ xếp hạng các địa bàn/mã đất có dữ liệu; không xác định hiện trạng, pháp lý hay quyền xây dựng.',
    'filters',jsonb_build_object('layer_id',p.layer_id,'ward_code',nullif(p.ward_code,''),
        'land_type_code',nullif(p.land_type_code,''),'land_type_name',nullif(p.land_type_name,'')),
    'group_by',p.group_by,'metrics',p.metrics,'order_by',p.order_by,
    'scope_count',q.scope_count,'available_scope_count',q.available_count,
    'unknown_filter_count',q.unknown_count,'no_match_scope_count',q.no_match_count,
    'quality_note_count',q.quality_note_count,
    'scope_status_counts',coalesce((SELECT jsonb_object_agg(s.status,s.n) FROM (
        SELECT status,count(*) AS n FROM scoped GROUP BY status
    ) s),'{}'::jsonb),
    'matched_count',(SELECT count(*) FROM matched),
    'truncated',(SELECT count(*) FROM matched)>p.row_limit,
    'status',CASE WHEN q.scope_count=0 THEN 'invalid_request'
        WHEN q.available_count=0 THEN 'missing_data'
        WHEN q.unknown_count>0 OR q.quality_note_count>0 THEN 'partial'
        WHEN NOT EXISTS(SELECT 1 FROM matched) THEN 'empty' ELSE 'ok' END,
    'rows',coalesce((SELECT jsonb_agg(row_data ORDER BY sort_value DESC NULLS LAST,area_code,land_type_code) FROM ranked),'[]'::jsonb)
)::text
FROM p CROSS JOIN quality q;

-- name: QueryMCPPlanningProjectsDataset :one
WITH request AS (
    SELECT sqlc.arg(request_json)::text::jsonb AS j
), p AS (
    SELECT (j#>>'{filters,layer_id}')::smallint AS layer_id,
        coalesce(j#>>'{filters,ward_code}', '') AS ward_code,
        coalesce(j#>>'{filters,project_name}', '') AS project_name,
        coalesce(j#>>'{filters,decision}', '') AS decision,
        coalesce(j#>>'{filters,term}', '') AS term,
        j->'metrics' AS metrics, coalesce(j->'group_by', '[]'::jsonb) AS group_by,
        j->>'order_by' AS order_by, (j->>'limit')::integer AS row_limit
    FROM request
), scoped AS (
    SELECT c.* FROM p CROSS JOIN mcp_public.planning_coverage c
    WHERE c.layer_id=p.layer_id AND (
        (p.ward_code<>'' AND c.admin_level=3 AND c.area_code=p.ward_code)
        OR (p.ward_code='' AND ((p.group_by ? 'ward' AND c.admin_level=3)
                  OR (NOT (p.group_by ? 'ward') AND c.admin_level=1)))
    )
), matched AS (
    SELECT d.* FROM p CROSS JOIN scoped c
    JOIN mcp_public.planning_projects d
      ON d.area_id=c.area_id AND d.layer_id=c.layer_id AND d.run_id=c.run_id
    WHERE c.status IN ('ok','no_match','missing_summary') AND c.run_id IS NOT NULL
      AND (p.project_name='' OR strpos(lower(public.unaccent(coalesce(d.project_name,''))),lower(public.unaccent(p.project_name)))>0)
      AND (p.decision='' OR strpos(lower(public.unaccent(coalesce(d.decision_number,''))),lower(public.unaccent(p.decision)))>0)
      AND (p.term='' OR strpos(lower(public.unaccent(concat_ws(' ',d.project_name,d.decision_number))),lower(public.unaccent(p.term)))>0)
), counts AS (
    SELECT c.area_code,c.area_name,c.admin_level,
        count(DISTINCT d.feature_id) AS project_count
    FROM scoped c LEFT JOIN matched d ON d.area_id=c.area_id
    WHERE c.status IN ('ok','no_match','missing_summary') AND c.run_id IS NOT NULL
    GROUP BY c.area_code,c.area_name,c.admin_level
), output_rows AS (
    SELECT jsonb_build_object('area_code',c.area_code,'area_name',c.area_name,'project_count',c.project_count)
        || CASE WHEN c.admin_level=3 THEN jsonb_build_object('ward_code',c.area_code,'ward_name',c.area_name) ELSE '{}'::jsonb END AS row_data,
        c.project_count AS sort_value,c.area_code AS area_key,''::text AS project_key
    FROM p CROSS JOIN counts c WHERE NOT (p.group_by ? 'project')
    UNION ALL
    SELECT jsonb_build_object('area_code',d.area_code,'area_name',d.area_name,'project_count',1,
                'project_name',d.project_name,'decision_number',d.decision_number,'raw_year',d.raw_year,
                'feature_id',d.feature_id,'object_id',d.object_id)
        || CASE WHEN d.admin_level=3 THEN jsonb_build_object('ward_code',d.area_code,'ward_name',d.area_name) ELSE '{}'::jsonb END,
        1::bigint,d.area_code,concat_ws(':',d.project_name,d.feature_id::text)
    FROM p CROSS JOIN matched d WHERE p.group_by ? 'project'
), ranked AS (
    SELECT * FROM output_rows ORDER BY sort_value DESC,area_key,project_key
    LIMIT (SELECT row_limit FROM p)
), quality AS (
    SELECT count(*) AS scope_count,
        count(*) FILTER (WHERE status IN ('ok','no_match','missing_summary') AND run_id IS NOT NULL) AS available_count,
        count(*) FILTER (WHERE status NOT IN ('ok','no_match','missing_summary') OR run_id IS NULL) AS unknown_count,
        (SELECT count(*) FROM counts WHERE project_count=0) AS no_match_count,
        count(*) FILTER (WHERE status='missing_summary') AS unprepared_summary_count,
        count(*) FILTER (WHERE status IN ('ok','no_match') AND note IS NOT NULL) AS quality_note_count,
        max(run_id) AS run_id,max(captured_at) AS captured_at,max(source_url) AS source_url
    FROM scoped
)
SELECT jsonb_build_object(
    'dataset','planning_projects','boundary_code','vn_admin_2025_34','layer_id',p.layer_id,
    'source','Bản đồ quy hoạch xây dựng Đà Nẵng, bản chụp đã nhập',
    'source_url',q.source_url,'run_id',q.run_id,'snapshot_label',q.captured_at,
    'scope_note','Đếm đối tượng ranh giới đồ án trong một lớp và từng địa bàn có dữ liệu. Một đồ án có thể giao nhiều xã/phường; không cộng các dòng theo xã/phường để suy ra tổng thành phố. Năm và quyết định là thuộc tính nguồn chưa xác minh hiệu lực. Truy vấn trực tiếp giao hình học hợp lệ đã nhập, kể cả địa bàn chưa có tổng hợp đo đạc; nếu chưa tổng hợp thì chất lượng/độ đầy đủ chưa được xác định riêng. Không khớp theo bộ lọc không chứng minh ngoài thực tế không có đồ án. Không phải danh mục phê duyệt đầy đủ.',
    'filters',jsonb_build_object('layer_id',p.layer_id,'ward_code',nullif(p.ward_code,''),
        'project_name',nullif(p.project_name,''),'decision',nullif(p.decision,''),'term',nullif(p.term,'')),
    'group_by',p.group_by,'metrics',p.metrics,'order_by',p.order_by,
    'scope_count',q.scope_count,'available_scope_count',q.available_count,
    'unknown_filter_count',q.unknown_count,'no_match_scope_count',q.no_match_count,
    'quality_note_count',q.quality_note_count,'unprepared_summary_count',q.unprepared_summary_count,
    'scope_status_counts',coalesce((SELECT jsonb_object_agg(s.status,s.n) FROM (
        SELECT status,count(*) AS n FROM scoped GROUP BY status
    ) s),'{}'::jsonb),
    'matched_count',(SELECT count(*) FROM matched),
    'truncated',(SELECT count(*) FROM output_rows)>p.row_limit,
    'status',CASE WHEN q.scope_count=0 THEN 'invalid_request'
        WHEN q.available_count=0 THEN 'missing_data'
        WHEN q.unknown_count>0 OR q.quality_note_count>0 OR q.unprepared_summary_count>0 THEN 'partial'
        WHEN NOT EXISTS(SELECT 1 FROM output_rows) THEN 'empty' ELSE 'ok' END,
    'rows',coalesce((SELECT jsonb_agg(row_data ORDER BY sort_value DESC,area_key,project_key) FROM ranked),'[]'::jsonb)
)::text
FROM p CROSS JOIN quality q;
