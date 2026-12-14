-- name: ListAssistantIndicatorCoverage :many
WITH boundary AS (
    SELECT id FROM gis.boundary_sets
    WHERE (sqlc.arg(boundary_code)::text = '' AND is_active)
       OR code = sqlc.arg(boundary_code)::text
    ORDER BY is_active DESC, id DESC LIMIT 1
)
SELECT c.period_year::smallint AS period_year,
       a.admin_level::smallint AS admin_level,
       count(DISTINCT a.id)::bigint AS area_count
FROM gold.market_indicator_candidates c
JOIN catalog.indicators i ON i.id = c.indicator_id AND i.is_active
JOIN gis.admin_areas a ON a.id = c.admin_area_id
JOIN boundary b ON b.id = a.boundary_set_id
WHERE i.code = sqlc.arg(indicator_code)::text
  AND a.admin_level IN (1,3) AND c.period_year IS NOT NULL
  AND (NOT sqlc.arg(total_only)::boolean OR c.extra_dimensions = '{}'::jsonb)
  AND (sqlc.arg(parent_area_id)::bigint = 0 OR a.parent_id = sqlc.arg(parent_area_id)::bigint)
GROUP BY c.period_year,a.admin_level
ORDER BY c.period_year DESC, a.admin_level;
