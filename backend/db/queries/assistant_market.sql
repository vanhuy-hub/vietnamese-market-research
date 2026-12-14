-- name: ListAssistantIndicatorAliases :many
SELECT i.code, terms.normalized_alias::text AS normalized_alias
FROM catalog.indicators AS i
CROSS JOIN LATERAL (
    SELECT a.normalized_alias FROM catalog.indicator_aliases AS a WHERE a.indicator_id = i.id
    UNION SELECT i.name
    UNION SELECT i.code
) AS terms
WHERE i.is_active
ORDER BY i.code, normalized_alias;

-- name: ListAssistantIndicatorYears :many
SELECT DISTINCT c.admin_area_id::bigint AS area_id, i.code,
       COALESCE(c.period_year, 0)::smallint AS period_year
FROM gold.market_indicator_candidates AS c
JOIN catalog.indicators AS i ON i.id = c.indicator_id
WHERE c.admin_area_id = ANY(sqlc.arg(area_ids)::bigint[])
  AND i.code = ANY(sqlc.arg(indicator_codes)::text[])
  AND i.is_active AND c.value IS NOT NULL
  AND c.period_year BETWEEN 1800 AND sqlc.arg(not_after_year)::smallint
ORDER BY area_id, i.code, period_year DESC;
