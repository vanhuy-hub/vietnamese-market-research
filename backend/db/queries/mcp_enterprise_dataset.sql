-- name: QueryMCPAllEnterpriseDataset :one
WITH request AS (
    SELECT sqlc.arg(request_json)::text::jsonb AS j
), p AS (
    SELECT coalesce(nullif(j#>>'{filters,source}',''),'all') AS source,
        coalesce(j#>>'{filters,industry}','') AS industry,
        coalesce(j#>>'{filters,ward_code}','') AS ward_code,
        coalesce(nullif(j#>>'{filters,ward_type}',''),'all') AS ward_type,
        j->'metrics' AS metrics,coalesce(j->'group_by','[]'::jsonb) AS group_by,
        j->>'order_by' AS order_by,(j->>'limit')::integer AS row_limit
    FROM request
), valid AS (
    SELECT (p.source='all' OR EXISTS(SELECT 1 FROM mcp_public.enterprise_catalogs c WHERE c.source=p.source))
        AND (p.ward_code='' OR EXISTS(SELECT 1 FROM mcp_public.enterprise_wards w WHERE w.ward_code=p.ward_code
            AND (p.ward_type='all' OR w.ward_type=p.ward_type))) AS scope_valid
    FROM p
), filtered AS (
    SELECT m.* FROM p CROSS JOIN mcp_public.enterprise_memberships m
    WHERE (p.source='all' OR m.source=p.source)
      AND (p.industry='' OR lower(m.industry_code)=lower(p.industry)
           OR strpos(lower(public.unaccent(concat_ws(' ',m.industry_group,m.industry_name))),
                     lower(public.unaccent(p.industry)))>0)
), canonical AS (
    SELECT DISTINCT ON (m.enterprise_id) m.*
    FROM filtered m
    ORDER BY m.enterprise_id,(m.ward_code IS NOT NULL) DESC,m.is_primary DESC,m.snapshot_at DESC,m.source
), matched AS (
    SELECT m.* FROM canonical m CROSS JOIN p CROSS JOIN valid v
    WHERE v.scope_valid AND (p.ward_code='' OR m.ward_code=p.ward_code)
      AND (p.ward_type='all' OR m.ward_type=p.ward_type)
), totals AS (
    SELECT count(*) AS matched_total,
        count(*) FILTER (WHERE ward_code IS NULL) AS unmapped_total,
        count(*) FILTER (WHERE ward_code IS NOT NULL) AS all_mapped_total,
        max(snapshot_at) AS snapshot_at
    FROM canonical
), scope_totals AS (
    SELECT count(*) AS scoped_total,
        count(*) FILTER (WHERE ward_code IS NOT NULL) AS mapped_total,
        count(*) FILTER (WHERE ward_code IS NOT NULL AND is_reference) AS reference_total
    FROM matched
), labelled AS (
    SELECT m.ward_code,m.is_reference,
        CASE WHEN p.group_by ? 'ward' THEN jsonb_build_object(
            'ward_code',m.ward_code,'ward_name',m.ward_name,'ward_type',m.ward_type) ELSE '{}'::jsonb END ||
        CASE WHEN p.group_by ? 'industry_group' THEN jsonb_build_object('industry_group',m.industry_group)
            ELSE '{}'::jsonb END AS dimensions
    FROM matched m CROSS JOIN p
    WHERE (NOT (p.group_by ? 'ward') OR m.ward_code IS NOT NULL)
      AND (NOT (p.group_by ? 'industry_group') OR m.industry_group IS NOT NULL)
), grouped AS (
    SELECT dimensions,count(*) AS enterprise_count,
        count(*) FILTER (WHERE ward_code IS NOT NULL) AS mapped_count,
        count(*) FILTER (WHERE ward_code IS NOT NULL AND is_reference) AS reference_count
    FROM labelled GROUP BY dimensions
), ranked AS (
    SELECT g.dimensions,
        CASE WHEN p.metrics ? 'enterprise_count' THEN jsonb_build_object('enterprise_count',g.enterprise_count)
            ELSE '{}'::jsonb END ||
        CASE WHEN p.metrics ? 'mapped_count' THEN jsonb_build_object('mapped_count',g.mapped_count)
            ELSE '{}'::jsonb END ||
        CASE WHEN p.metrics ? 'reference_count' THEN jsonb_build_object('reference_count',g.reference_count)
            ELSE '{}'::jsonb END ||
        CASE WHEN p.metrics ? 'share_pct' THEN jsonb_build_object('share_pct',
            round(100.0*g.mapped_count/NULLIF(t.mapped_total,0),2)) ELSE '{}'::jsonb END AS observations,
        CASE p.order_by WHEN 'mapped_count' THEN g.mapped_count
            WHEN 'reference_count' THEN g.reference_count
            WHEN 'share_pct' THEN 100.0*g.mapped_count/NULLIF(t.mapped_total,0)
            ELSE g.enterprise_count END AS sort_value
    FROM grouped g CROSS JOIN p CROSS JOIN scope_totals t
    ORDER BY sort_value DESC NULLS LAST,g.dimensions
    LIMIT (SELECT row_limit FROM p)
)
SELECT jsonb_build_object(
    'dataset','danang_enterprises','boundary_code','vn_admin_2025_34',
    'source_scope',p.source,'source',CASE WHEN p.source='all' THEN 'Các danh mục doanh nghiệp Đà Nẵng đã nhập'
        ELSE (SELECT label FROM mcp_public.enterprise_catalogs c WHERE c.source=p.source) END,
    'snapshot_label',t.snapshot_at,
    'scope_note','Số hồ sơ doanh nghiệp trong các danh mục đã nhập, không phải thống kê toàn bộ doanh nghiệp đang hoạt động. Mỗi doanh nghiệp chỉ tính một lần; ưu tiên hồ sơ có điểm phù hợp, sau đó hồ sơ chính và bản cập nhật mới hơn. Xã/phường theo vị trí bản đồ, gồm điểm tham khảo chưa xác minh; không xác nhận địa chỉ thực tế. Tỷ trọng theo tổng số doanh nghiệp có điểm trong phạm vi lọc trước khi giới hạn top. matched_total/unmapped_total theo ngành và nguồn trên toàn thành phố; mapped_total/reference_total theo phạm vi địa bàn đã chọn. Nhóm ngành chưa phân loại không được xếp hạng.',
    'filters',jsonb_build_object('source',p.source,'industry',nullif(p.industry,''),'ward_code',nullif(p.ward_code,''),'ward_type',p.ward_type),
    'metrics',p.metrics,'group_by',p.group_by,'order_by',p.order_by,
    'matched_count',st.scoped_total,'matched_total',t.matched_total,'mapped_total',st.mapped_total,
    'unmapped_total',t.unmapped_total,'outside_scope_count',t.all_mapped_total-st.mapped_total,
    'reference_total',st.reference_total,'share_denominator',st.mapped_total,'unknown_industry_count',(SELECT count(*) FROM matched WHERE industry_group IS NULL),
    'truncated',(SELECT count(*) FROM grouped)>p.row_limit,
    'status',CASE WHEN NOT v.scope_valid THEN 'invalid_request'
        WHEN NOT EXISTS(SELECT 1 FROM mcp_public.enterprise_memberships m WHERE p.source='all' OR m.source=p.source) THEN 'missing_data'
        WHEN NOT EXISTS(SELECT 1 FROM grouped) THEN 'empty' ELSE 'ok' END,
    'rows',coalesce((SELECT jsonb_agg(dimensions||observations ORDER BY sort_value DESC NULLS LAST,dimensions) FROM ranked),'[]'::jsonb)
)::text
FROM p CROSS JOIN totals t CROSS JOIN scope_totals st CROSS JOIN valid v;
