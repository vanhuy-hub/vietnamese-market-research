-- ============================================================
-- KPI 1: Indicator snapshot of a province
-- ============================================================

-- name: GetMarketAreaByID :one
SELECT
    area.id,
    area.code,
    area.name,

    COALESCE(
        area.source_properties->>'fullName',
        area.name
    )::text AS full_name,

    area.admin_level,
    area.admin_type,

    boundary_set.id AS boundary_set_id,
    boundary_set.code AS boundary_code,
    boundary_set.name AS boundary_name

FROM gis.admin_areas AS area

JOIN gis.boundary_sets AS boundary_set
    ON boundary_set.id = area.boundary_set_id

WHERE area.id = sqlc.arg(area_id)::bigint;


-- name: ListAreaIndicatorValues :many
WITH ranked_facts AS (
    SELECT
        candidate.id,
        candidate.admin_area_id,
        candidate.indicator_id,
        candidate.period_year,
        candidate.value,
        candidate.unit,
        candidate.extra_dimensions,
        candidate.dataset_id,
        candidate.source_name,
        candidate.source_database,
        candidate.source_table,
        candidate.data_origin,
        candidate.crosswalk_code,
        candidate.aggregation_method,
        candidate.rule_version,
        candidate.source_area_count,
        candidate.expected_source_area_count,

        ROW_NUMBER() OVER (
            PARTITION BY
                candidate.admin_area_id,
                candidate.indicator_id,
                candidate.period_year,
                candidate.extra_dimensions

            ORDER BY
                candidate.origin_priority ASC,
                candidate.source_updated_at DESC NULLS LAST,
                candidate.id DESC
        ) AS snapshot_rank

    FROM gold.market_indicator_candidates AS candidate

    WHERE candidate.admin_area_id = sqlc.arg(area_id)::bigint

      AND candidate.period_year IN (
          sqlc.arg(target_year)::smallint,
          (
              sqlc.arg(target_year)::smallint - 1
          )::smallint
      )
),

latest_facts AS (
    SELECT
        id,
        admin_area_id,
        indicator_id,
        period_year,
        value,
        unit,
        extra_dimensions,
        dataset_id,
        source_name,
        source_database,
        source_table,
        data_origin,
        crosswalk_code,
        aggregation_method,
        rule_version,
        source_area_count,
        expected_source_area_count

    FROM ranked_facts

    WHERE snapshot_rank = 1
)

SELECT
    indicator.id AS indicator_id,
    indicator.code AS indicator_code,
    indicator.name AS indicator_name,
    indicator.domain,

    COALESCE(
        indicator.description,
        ''
    )::text AS description,

   sqlc.arg(target_year)::smallint AS period_year,

COALESCE(
    current_fact.value,
    0::numeric
)::double precision AS value,


(
    CASE
        WHEN previous_fact.value IS NULL
            THEN false
        ELSE true
    END
)::boolean AS has_previous_value,

COALESCE(
    previous_fact.value,
    0::numeric
)::double precision AS previous_value,

COALESCE(
    current_fact.value - previous_fact.value,
    0::numeric
)::double precision AS absolute_change,


(
    CASE
        WHEN previous_fact.value IS NULL
            OR previous_fact.value = 0
            THEN false
        ELSE true
    END
)::boolean AS has_percent_change,

(
    CASE
        WHEN previous_fact.value IS NULL
            OR previous_fact.value = 0
            THEN 0::numeric

        ELSE
            (
                (
                    current_fact.value
                    - previous_fact.value
                )
                / ABS(previous_fact.value)
            ) * 100
    END
)::double precision AS percent_change,


COALESCE(
    current_fact.unit,
    ''
)::text AS unit,
    current_fact.extra_dimensions,

    (current_fact.dataset_id IS NOT NULL)::boolean AS has_dataset_id,
    COALESCE(current_fact.dataset_id, 0::bigint)::bigint AS dataset_id,
    current_fact.source_name,
    current_fact.source_database,
    current_fact.source_table,
    current_fact.data_origin,
    current_fact.crosswalk_code,
    current_fact.aggregation_method,
    current_fact.rule_version,
    current_fact.source_area_count,
    current_fact.expected_source_area_count,

    previous_fact.dataset_id AS previous_dataset_id,
    previous_fact.source_name AS previous_source_name,
    previous_fact.source_database AS previous_source_database,
    previous_fact.source_table AS previous_source_table,
    previous_fact.data_origin AS previous_data_origin,
    previous_fact.crosswalk_code AS previous_crosswalk_code,
    previous_fact.aggregation_method AS previous_aggregation_method,
    previous_fact.rule_version AS previous_rule_version,
    previous_fact.source_area_count AS previous_source_area_count,
    previous_fact.expected_source_area_count
        AS previous_expected_source_area_count

FROM latest_facts AS current_fact

JOIN catalog.indicators AS indicator
    ON indicator.id = current_fact.indicator_id
   AND indicator.is_active = true

LEFT JOIN latest_facts AS previous_fact
    ON previous_fact.admin_area_id
        = current_fact.admin_area_id

   AND previous_fact.indicator_id
        = current_fact.indicator_id

   AND previous_fact.extra_dimensions
        = current_fact.extra_dimensions

   AND previous_fact.period_year
        = (
            current_fact.period_year - 1
        )::smallint

WHERE current_fact.period_year
    = sqlc.arg(target_year)::smallint

ORDER BY
    indicator.domain,
    indicator.name,
    current_fact.extra_dimensions::text;


-- ============================================================
-- KPI 2: Years that contain usable data for an area
-- ============================================================

-- name: ListAvailableMarketYears :many
SELECT DISTINCT
    COALESCE(candidate.period_year, 0)::smallint AS period_year
FROM gold.market_indicator_candidates AS candidate
JOIN catalog.indicators AS indicator
    ON indicator.id = candidate.indicator_id
WHERE candidate.admin_area_id = sqlc.arg(area_id)::bigint
  AND indicator.is_active = true
ORDER BY 1 ASC;


-- ============================================================
-- Shared indicator metadata used by KPI 3 and KPI 5
-- ============================================================

-- name: GetMarketIndicatorByCode :one
SELECT
    indicator.id,
    indicator.code,
    indicator.name,
    indicator.domain,
    COALESCE(indicator.description, '')::text AS description,
    COALESCE(indicator.default_unit, '')::text AS default_unit,
    indicator.higher_is_better,
    indicator.metadata
FROM catalog.indicators AS indicator
WHERE indicator.code = sqlc.arg(indicator_code)::text
  AND indicator.is_active = true;


-- name: GetMarketIndicatorAggregationRule :one
SELECT
    aggregation_rule.method,
    COALESCE(numerator.code, '')::text AS numerator_indicator_code,
    COALESCE(denominator.code, '')::text AS denominator_indicator_code,
    aggregation_rule.multiplier::double precision AS multiplier,
    aggregation_rule.rule_version,
    COALESCE(aggregation_rule.methodology_url, '')::text
        AS methodology_url,
    COALESCE(aggregation_rule.unsupported_reason, '')::text
        AS unsupported_reason
FROM catalog.indicators AS indicator
JOIN catalog.indicator_aggregation_rules AS aggregation_rule
    ON aggregation_rule.indicator_id = indicator.id
   AND aggregation_rule.is_active = true
LEFT JOIN catalog.indicators AS numerator
    ON numerator.id = aggregation_rule.numerator_indicator_id
LEFT JOIN catalog.indicators AS denominator
    ON denominator.id = aggregation_rule.denominator_indicator_id
WHERE indicator.code = sqlc.arg(indicator_code)::text
  AND indicator.is_active = true;


-- ============================================================
-- KPI 3: Time series of one indicator in an area
-- ============================================================

-- name: ListMarketIndicatorSeries :many
WITH ranked_facts AS (
    SELECT
        candidate.id,
        COALESCE(candidate.period_year, 0)::smallint AS period_year,
        COALESCE(candidate.value, 0::numeric)::double precision AS value,
        candidate.unit,
        candidate.extra_dimensions,
        candidate.dataset_id,
        candidate.source_name,
        candidate.source_database,
        candidate.source_table,
        candidate.data_origin,
        candidate.crosswalk_code,
        candidate.aggregation_method,
        candidate.rule_version,
        candidate.source_area_count,
        candidate.expected_source_area_count,

        ROW_NUMBER() OVER (
            PARTITION BY
                candidate.admin_area_id,
                candidate.indicator_id,
                candidate.period_year,
                candidate.extra_dimensions
            ORDER BY
                candidate.origin_priority ASC,
                candidate.source_updated_at DESC NULLS LAST,
                candidate.id DESC
        ) AS snapshot_rank
    FROM gold.market_indicator_candidates AS candidate
    JOIN catalog.indicators AS indicator
        ON indicator.id = candidate.indicator_id
    WHERE candidate.admin_area_id = sqlc.arg(area_id)::bigint
      AND indicator.code = sqlc.arg(indicator_code)::text
      AND candidate.period_year BETWEEN
          sqlc.arg(from_year)::smallint
          AND sqlc.arg(to_year)::smallint
      AND indicator.is_active = true
)
SELECT
    period_year,
    value,
    unit,
    extra_dimensions,
    (dataset_id IS NOT NULL)::boolean AS has_dataset_id,
    COALESCE(dataset_id, 0::bigint)::bigint AS dataset_id,
    source_name,
    source_database,
    source_table,
    data_origin,
    crosswalk_code,
    aggregation_method,
    rule_version,
    source_area_count,
    expected_source_area_count
FROM ranked_facts
WHERE snapshot_rank = 1
ORDER BY
    extra_dimensions::text,
    unit,
    period_year ASC;


-- ============================================================
-- KPI 4: Indicators that have usable data in an area
-- ============================================================

-- name: ListAvailableMarketIndicators :many
SELECT
    indicator.id,
    indicator.code,
    indicator.name,
    indicator.domain,
    COALESCE(indicator.description, '')::text AS description,
    COALESCE(indicator.default_unit, '')::text AS default_unit
FROM catalog.indicators AS indicator
WHERE indicator.is_active = true
  AND (
      sqlc.arg(domain)::text = ''
      OR indicator.domain = sqlc.arg(domain)::text
  )
  AND EXISTS (
      SELECT 1
      FROM gold.market_indicator_candidates AS candidate
      WHERE candidate.admin_area_id = sqlc.arg(area_id)::bigint
        AND candidate.indicator_id = indicator.id
  )
ORDER BY
    indicator.domain,
    indicator.name,
    indicator.code;


-- ============================================================
-- KPI 5: Sources that define and publish an indicator
-- ============================================================

-- name: ListMarketIndicatorSources :many
SELECT
    source.code AS source_code,
    source.name AS source_name,
    source.publisher,
    COALESCE(source.base_url, '')::text AS base_url,
    dataset.id AS dataset_id,
    dataset.title AS dataset_title,
    dataset.source_database,
    dataset.source_table
FROM catalog.indicators AS indicator
JOIN catalog.dataset_indicators AS dataset_indicator
    ON dataset_indicator.indicator_id = indicator.id
JOIN catalog.datasets AS dataset
    ON dataset.id = dataset_indicator.dataset_id
JOIN catalog.sources AS source
    ON source.id = dataset.source_id
WHERE indicator.code = sqlc.arg(indicator_code)::text
  AND indicator.is_active = true
  AND dataset.is_active = true
ORDER BY
    source.name,
    dataset.title,
    dataset.id;


-- ============================================================
-- API 6/7 shared boundary lookup
-- ============================================================

-- name: GetMarketBoundarySetByCode :one
SELECT
    boundary_set.id,
    boundary_set.code,
    boundary_set.name
FROM gis.boundary_sets AS boundary_set
WHERE boundary_set.code = sqlc.arg(boundary_code)::text;


-- ============================================================
-- API 6: Province polygons and one headline indicator value
-- ============================================================

-- name: ListMarketMapLayerAreas :many
WITH ranked_candidates AS (
    SELECT
        candidate.*,
        ROW_NUMBER() OVER (
            PARTITION BY candidate.admin_area_id
            ORDER BY
                candidate.origin_priority ASC,
                candidate.source_updated_at DESC NULLS LAST,
                candidate.id DESC
        ) AS snapshot_rank
    FROM gold.market_indicator_candidates AS candidate
    JOIN gis.admin_areas AS candidate_area
        ON candidate_area.id = candidate.admin_area_id
       AND candidate_area.boundary_set_id
            = sqlc.arg(boundary_set_id)::bigint
       AND candidate_area.admin_level = 1
    WHERE candidate.indicator_id = sqlc.arg(indicator_id)::bigint
      AND candidate.period_year = sqlc.arg(period_year)::smallint
      -- Map and ranking require exactly one comparable value per province.
      AND candidate.extra_dimensions = '{}'::jsonb
),
latest_candidates AS (
    SELECT *
    FROM ranked_candidates
    WHERE snapshot_rank = 1
)
SELECT
    area.id AS area_id,
    area.code AS area_code,
    area.name AS area_name,
    COALESCE(
        area.source_properties->>'fullName',
        area.name
    )::text AS area_full_name,
    CASE
        WHEN area.geom IS NULL THEN 'null'::jsonb
        ELSE ST_AsGeoJSON(area.geom)::jsonb
    END AS geometry,

    (fact.id IS NOT NULL)::boolean AS has_data,
    COALESCE(fact.value, 0::numeric)::double precision AS value,
    COALESCE(fact.unit, '')::text AS unit,

    (fact.dataset_id IS NOT NULL)::boolean AS has_dataset_id,
    COALESCE(fact.dataset_id, 0::bigint)::bigint AS dataset_id,
    COALESCE(fact.source_name, '')::text AS source_name,
    COALESCE(fact.source_database, '')::text AS source_database,
    COALESCE(fact.source_table, '')::text AS source_table,
    COALESCE(fact.data_origin, '')::text AS data_origin,
    fact.crosswalk_code,
    fact.aggregation_method,
    fact.rule_version,
    fact.source_area_count,
    fact.expected_source_area_count
FROM gis.admin_areas AS area
LEFT JOIN latest_candidates AS fact
    ON fact.admin_area_id = area.id
WHERE area.boundary_set_id = sqlc.arg(boundary_set_id)::bigint
  AND area.admin_level = 1
ORDER BY area.code ASC;


-- ============================================================
-- API 7: Stable province ranking over the same selected facts
-- ============================================================

-- name: ListMarketRankings :many
WITH ranked_candidates AS (
    SELECT
        candidate.*,
        ROW_NUMBER() OVER (
            PARTITION BY candidate.admin_area_id
            ORDER BY
                candidate.origin_priority ASC,
                candidate.source_updated_at DESC NULLS LAST,
                candidate.id DESC
        ) AS snapshot_rank
    FROM gold.market_indicator_candidates AS candidate
    JOIN gis.admin_areas AS area
        ON area.id = candidate.admin_area_id
       AND area.boundary_set_id = sqlc.arg(boundary_set_id)::bigint
       AND area.admin_level = COALESCE(NULLIF(sqlc.arg(target_admin_level)::smallint, 0), 1)
       AND (sqlc.arg(parent_area_id)::bigint = 0 OR area.parent_id = sqlc.arg(parent_area_id)::bigint)
    WHERE candidate.indicator_id = sqlc.arg(indicator_id)::bigint
      AND candidate.period_year = sqlc.arg(period_year)::smallint
      AND candidate.extra_dimensions = '{}'::jsonb
),
selected_facts AS (
    SELECT *
    FROM ranked_candidates
    WHERE snapshot_rank = 1
),
ranked_areas AS (
    SELECT
        area.id AS area_id,
        area.code AS area_code,
        area.name AS area_name,
        COALESCE(
            area.source_properties->>'fullName',
            area.name
        )::text AS area_full_name,
        fact.value::double precision AS value,
        fact.unit,
        fact.dataset_id,
        fact.source_name,
        fact.source_database,
        fact.source_table,
        fact.data_origin,
        fact.crosswalk_code,
        fact.aggregation_method,
        fact.rule_version,
        fact.source_area_count,
        fact.expected_source_area_count,
        RANK() OVER (
            ORDER BY
                CASE
                    WHEN sqlc.arg(sort_desc)::boolean THEN fact.value
                END DESC,
                CASE
                    WHEN NOT sqlc.arg(sort_desc)::boolean THEN fact.value
                END ASC
        )::bigint AS rank
    FROM selected_facts AS fact
    JOIN gis.admin_areas AS area
        ON area.id = fact.admin_area_id
)
SELECT
    area_id,
    area_code,
    area_name,
    area_full_name,
    value,
    unit,
    rank,
    (dataset_id IS NOT NULL)::boolean AS has_dataset_id,
    COALESCE(dataset_id, 0::bigint)::bigint AS dataset_id,
    source_name,
    source_database,
    source_table,
    data_origin,
    crosswalk_code,
    aggregation_method,
    rule_version,
    source_area_count,
    expected_source_area_count
FROM ranked_areas
WHERE (sqlc.arg(target_area_id)::bigint = 0 OR area_id = sqlc.arg(target_area_id)::bigint)
  AND (SELECT count(DISTINCT unit) FROM selected_facts) = 1
ORDER BY
    CASE
        WHEN sqlc.arg(sort_desc)::boolean THEN value
    END DESC,
    CASE
        WHEN NOT sqlc.arg(sort_desc)::boolean THEN value
    END ASC,
    area_code ASC
LIMIT sqlc.arg(result_limit)::integer
OFFSET sqlc.arg(result_offset)::integer;


-- name: CountMarketRankings :one
WITH ranked_candidates AS (
    SELECT
        candidate.admin_area_id,
        ROW_NUMBER() OVER (
            PARTITION BY candidate.admin_area_id
            ORDER BY
                candidate.origin_priority ASC,
                candidate.source_updated_at DESC NULLS LAST,
                candidate.id DESC
        ) AS snapshot_rank
    FROM gold.market_indicator_candidates AS candidate
    JOIN gis.admin_areas AS area
        ON area.id = candidate.admin_area_id
       AND area.boundary_set_id = sqlc.arg(boundary_set_id)::bigint
       AND area.admin_level = COALESCE(NULLIF(sqlc.arg(target_admin_level)::smallint, 0), 1)
       AND (sqlc.arg(parent_area_id)::bigint = 0 OR area.parent_id = sqlc.arg(parent_area_id)::bigint)
    WHERE candidate.indicator_id = sqlc.arg(indicator_id)::bigint
      AND candidate.period_year = sqlc.arg(period_year)::smallint
      AND candidate.extra_dimensions = '{}'::jsonb
)
SELECT COUNT(*)::bigint
FROM ranked_candidates
WHERE snapshot_rank = 1;


-- ============================================================
-- API 9: Set-based market screening over one boundary and year
-- ============================================================

-- name: ListMarketIndicatorsByCodes :many
SELECT
    indicator.id,
    indicator.code,
    indicator.name,
    indicator.domain,
    COALESCE(indicator.description, '')::text AS description,
    COALESCE(indicator.default_unit, '')::text AS default_unit,
    indicator.higher_is_better,
    indicator.metadata
FROM catalog.indicators AS indicator
WHERE indicator.code = ANY(sqlc.arg(indicator_codes)::text[])
  AND indicator.is_active = true
ORDER BY indicator.code;


-- name: ScreenMarketAreas :many
WITH criteria_input AS (
    SELECT
        item.ordinality::integer AS criterion_order,
        btrim(item.value->>'indicator_code')::text AS indicator_code,
        lower(btrim(item.value->>'operator'))::text AS operator,
        (item.value->>'threshold')::numeric AS threshold
    FROM jsonb_array_elements(sqlc.arg(criteria)::jsonb)
        WITH ORDINALITY AS item(value, ordinality)
),
requested_codes AS (
    SELECT indicator_code AS code
    FROM criteria_input
    UNION
    SELECT sqlc.arg(sort_indicator_code)::text
),
requested_indicators AS (
    SELECT indicator.id, indicator.code
    FROM catalog.indicators AS indicator
    JOIN requested_codes
        ON requested_codes.code = indicator.code
    WHERE indicator.is_active = true
),
ranked_candidates AS (
    SELECT
        candidate.*,
        ROW_NUMBER() OVER (
            PARTITION BY
                candidate.admin_area_id,
                candidate.indicator_id
            ORDER BY
                candidate.origin_priority ASC,
                candidate.source_updated_at DESC NULLS LAST,
                candidate.id DESC
        ) AS snapshot_rank
    FROM gold.market_indicator_candidates AS candidate
    JOIN gis.admin_areas AS area
        ON area.id = candidate.admin_area_id
       AND area.boundary_set_id = sqlc.arg(boundary_set_id)::bigint
       AND area.admin_level = COALESCE(NULLIF(sqlc.arg(target_admin_level)::smallint, 0), 1)
       AND (sqlc.arg(parent_area_id)::bigint = 0 OR area.parent_id = sqlc.arg(parent_area_id)::bigint)
    JOIN requested_indicators AS requested_indicator
        ON requested_indicator.id = candidate.indicator_id
    WHERE candidate.period_year = sqlc.arg(period_year)::smallint
      AND candidate.extra_dimensions = '{}'::jsonb
),
latest_candidates AS (
    SELECT *
    FROM ranked_candidates
    WHERE snapshot_rank = 1
),
matched_areas AS (
    SELECT
        area.id,
        area.code,
        area.name,
        COALESCE(
            area.source_properties->>'fullName',
            area.name
        )::text AS full_name
    FROM gis.admin_areas AS area
    CROSS JOIN criteria_input AS criterion
    JOIN requested_indicators AS criterion_indicator
        ON criterion_indicator.code = criterion.indicator_code
    LEFT JOIN latest_candidates AS fact
        ON fact.admin_area_id = area.id
       AND fact.indicator_id = criterion_indicator.id
    WHERE area.boundary_set_id = sqlc.arg(boundary_set_id)::bigint
      AND area.admin_level = COALESCE(NULLIF(sqlc.arg(target_admin_level)::smallint, 0), 1)
       AND (sqlc.arg(parent_area_id)::bigint = 0 OR area.parent_id = sqlc.arg(parent_area_id)::bigint)
    GROUP BY area.id, area.code, area.name, area.source_properties
    HAVING BOOL_AND(
        fact.id IS NOT NULL
        AND (SELECT count(DISTINCT c.unit) FROM latest_candidates c WHERE c.indicator_id = criterion_indicator.id) = 1
        AND CASE criterion.operator
            WHEN 'gte' THEN fact.value >= criterion.threshold
            WHEN 'lte' THEN fact.value <= criterion.threshold
            WHEN 'gt' THEN fact.value > criterion.threshold
            WHEN 'lt' THEN fact.value < criterion.threshold
            WHEN 'eq' THEN fact.value = criterion.threshold
            ELSE false
        END
    )
),
eligible_areas AS (
    SELECT
        area.id AS area_id,
        area.code AS area_code,
        area.name AS area_name,
        area.full_name AS area_full_name,
        sort_fact.value::double precision AS sort_value,
        sort_fact.unit AS sort_unit,
        sort_fact.dataset_id AS sort_dataset_id,
        sort_fact.source_name AS sort_source_name,
        sort_fact.source_database AS sort_source_database,
        sort_fact.source_table AS sort_source_table,
        sort_fact.data_origin AS sort_data_origin,
        sort_fact.crosswalk_code AS sort_crosswalk_code,
        sort_fact.aggregation_method AS sort_aggregation_method,
        sort_fact.rule_version AS sort_rule_version,
        sort_fact.source_area_count AS sort_source_area_count,
        sort_fact.expected_source_area_count
            AS sort_expected_source_area_count,
        (
            SELECT jsonb_agg(
                jsonb_build_object(
                    'indicator_code', criterion.indicator_code,
                    'value', criterion_fact.value,
                    'unit', criterion_fact.unit,
                    'dataset_id', criterion_fact.dataset_id,
                    'source_name', criterion_fact.source_name,
                    'source_database', criterion_fact.source_database,
                    'source_table', criterion_fact.source_table,
                    'data_origin', criterion_fact.data_origin,
                    'crosswalk_code', criterion_fact.crosswalk_code,
                    'aggregation_method', criterion_fact.aggregation_method,
                    'rule_version', criterion_fact.rule_version,
                    'source_area_count', criterion_fact.source_area_count,
                    'expected_source_area_count',
                        criterion_fact.expected_source_area_count
                )
                ORDER BY criterion.criterion_order
            )
            FROM criteria_input AS criterion
            JOIN requested_indicators AS criterion_indicator
                ON criterion_indicator.code = criterion.indicator_code
            JOIN latest_candidates AS criterion_fact
                ON criterion_fact.admin_area_id = area.id
               AND criterion_fact.indicator_id = criterion_indicator.id
        ) AS criterion_values
    FROM matched_areas AS area
    JOIN requested_indicators AS sort_indicator
        ON sort_indicator.code = sqlc.arg(sort_indicator_code)::text
    JOIN latest_candidates AS sort_fact
        ON sort_fact.admin_area_id = area.id
       AND sort_fact.indicator_id = sort_indicator.id
),
screening_summary AS (
    SELECT COUNT(*)::bigint AS total_count
    FROM eligible_areas
),
paged_areas AS (
    SELECT
        eligible_areas.*,
        ROW_NUMBER() OVER (
            ORDER BY
                CASE
                    WHEN sqlc.arg(sort_desc)::boolean
                        THEN sort_value
                END DESC,
                CASE
                    WHEN NOT sqlc.arg(sort_desc)::boolean
                        THEN sort_value
                END ASC,
                area_code ASC
        )::bigint AS page_position
    FROM eligible_areas
    ORDER BY
        CASE
            WHEN sqlc.arg(sort_desc)::boolean THEN sort_value
        END DESC,
        CASE
            WHEN NOT sqlc.arg(sort_desc)::boolean THEN sort_value
        END ASC,
        area_code ASC
    LIMIT sqlc.arg(result_limit)::integer
    OFFSET sqlc.arg(result_offset)::integer
)
SELECT
    screening_summary.total_count,
    (paged_area.area_id IS NOT NULL)::boolean AS has_item,
    COALESCE(paged_area.area_id, 0::bigint)::bigint AS area_id,
    COALESCE(paged_area.area_code, '')::text AS area_code,
    COALESCE(paged_area.area_name, '')::text AS area_name,
    COALESCE(paged_area.area_full_name, '')::text AS area_full_name,
    COALESCE(paged_area.criterion_values, '[]'::jsonb) AS criterion_values,
    COALESCE(paged_area.sort_value, 0::double precision)::double precision
        AS sort_value,
    COALESCE(paged_area.sort_unit, '')::text AS sort_unit,
    (paged_area.sort_dataset_id IS NOT NULL)::boolean
        AS sort_has_dataset_id,
    COALESCE(paged_area.sort_dataset_id, 0::bigint)::bigint
        AS sort_dataset_id,
    COALESCE(paged_area.sort_source_name, '')::text AS sort_source_name,
    COALESCE(paged_area.sort_source_database, '')::text
        AS sort_source_database,
    COALESCE(paged_area.sort_source_table, '')::text AS sort_source_table,
    COALESCE(paged_area.sort_data_origin, '')::text AS sort_data_origin,
    paged_area.sort_crosswalk_code,
    paged_area.sort_aggregation_method,
    paged_area.sort_rule_version,
    paged_area.sort_source_area_count,
    paged_area.sort_expected_source_area_count
FROM screening_summary
LEFT JOIN paged_areas AS paged_area ON true
ORDER BY paged_area.page_position ASC NULLS LAST;


-- ============================================================
-- API 10: Relative highlights for one province in its boundary
-- ============================================================

-- name: ListMarketAreaHighlights :many
WITH highlight_indicators AS (
    SELECT
        indicator.id,
        indicator.code,
        indicator.name,
        indicator.domain,
        COALESCE(indicator.description, '')::text AS description,
        COALESCE(indicator.default_unit, '')::text AS default_unit,
        indicator.higher_is_better,
        CASE
            WHEN indicator.metadata #>> '{market_highlight,priority}'
                ~ '^[0-9]+$'
                THEN (
                    indicator.metadata #>> '{market_highlight,priority}'
                )::integer
            ELSE 100
        END AS highlight_priority
    FROM catalog.indicators AS indicator
    WHERE indicator.is_active = true
      AND COALESCE(
          (
              indicator.metadata
                  #>> '{market_highlight,enabled}'
          )::boolean,
          false
      ) = true
),
ranked_candidates AS (
    SELECT
        candidate.*,
        ROW_NUMBER() OVER (
            PARTITION BY
                candidate.admin_area_id,
                candidate.indicator_id
            ORDER BY
                candidate.origin_priority ASC,
                candidate.source_updated_at DESC NULLS LAST,
                candidate.id DESC
        ) AS snapshot_rank
    FROM gold.market_indicator_candidates AS candidate
    JOIN gis.admin_areas AS area
        ON area.id = candidate.admin_area_id
       AND area.boundary_set_id = sqlc.arg(boundary_set_id)::bigint
       AND area.admin_level = 1
    JOIN highlight_indicators AS indicator
        ON indicator.id = candidate.indicator_id
    WHERE candidate.period_year = sqlc.arg(period_year)::smallint
      AND candidate.extra_dimensions = '{}'::jsonb
),
latest_candidates AS (
    SELECT *
    FROM ranked_candidates
    WHERE snapshot_rank = 1
),
relative_positions AS (
    SELECT
        fact.*,
        RANK() OVER (
            PARTITION BY fact.indicator_id
            ORDER BY fact.value DESC
        )::bigint AS rank_desc,
        RANK() OVER (
            PARTITION BY fact.indicator_id
            ORDER BY fact.value ASC
        )::bigint AS rank_asc,
        COUNT(*) OVER (
            PARTITION BY fact.indicator_id
        )::bigint AS compared_area_count,
        PERCENT_RANK() OVER (
            PARTITION BY fact.indicator_id
            ORDER BY fact.value ASC
        )::double precision * 100::double precision AS percentile
    FROM latest_candidates AS fact
),
selected_highlights AS (
    SELECT
        indicator.id AS indicator_id,
        indicator.code AS indicator_code,
        indicator.name AS indicator_name,
        indicator.domain,
        indicator.description,
        indicator.default_unit,
        indicator.higher_is_better,
        indicator.highlight_priority,
        position.value::double precision AS value,
        position.unit,
        position.dataset_id,
        position.source_name,
        position.source_database,
        position.source_table,
        position.data_origin,
        position.crosswalk_code,
        position.aggregation_method,
        position.rule_version,
        position.source_area_count,
        position.expected_source_area_count,
        position.rank_desc,
        position.rank_asc,
        position.compared_area_count,
        position.percentile::double precision AS percentile,
        CASE
            WHEN position.rank_desc <= position.rank_asc THEN 'high'
            ELSE 'low'
        END::text AS direction,
        CASE
            WHEN position.rank_desc <= position.rank_asc
                THEN position.rank_desc
            ELSE position.rank_asc
        END::bigint AS relative_rank
    FROM relative_positions AS position
    JOIN highlight_indicators AS indicator
        ON indicator.id = position.indicator_id
    WHERE position.admin_area_id = sqlc.arg(area_id)::bigint
      AND position.compared_area_count
            >= sqlc.arg(min_peer_count)::bigint
      AND LEAST(position.rank_desc, position.rank_asc)
            <= CEIL(
                position.compared_area_count::double precision
                * sqlc.arg(extreme_fraction)::double precision
            )
)
SELECT
    indicator_id,
    indicator_code,
    indicator_name,
    domain,
    description,
    default_unit,
    higher_is_better,
    value,
    unit,
    direction,
    relative_rank,
    compared_area_count,
    percentile,
    (dataset_id IS NOT NULL)::boolean AS has_dataset_id,
    COALESCE(dataset_id, 0::bigint)::bigint AS dataset_id,
    source_name,
    source_database,
    source_table,
    data_origin,
    crosswalk_code,
    aggregation_method,
    rule_version,
    source_area_count,
    expected_source_area_count
FROM selected_highlights
ORDER BY
    relative_rank::numeric / compared_area_count::numeric ASC,
    highlight_priority ASC,
    indicator_code ASC
LIMIT sqlc.arg(result_limit)::integer;
