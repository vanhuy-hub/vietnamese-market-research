package marketscore

// The candidate ranking is repeated intentionally in both statements: it
// guarantees one reviewed fact per area/indicator/year before any score is
// calculated. Empty extra_dimensions prevents mixing subgroup observations.
const economicGrowthSQL = `
WITH ranked_candidates AS (
    SELECT
        candidate.*,
        row_number() OVER (
            PARTITION BY candidate.admin_area_id, candidate.indicator_id, candidate.period_year
            ORDER BY candidate.origin_priority, candidate.source_updated_at DESC, candidate.id DESC
        ) AS candidate_rank
    FROM gold.market_indicator_candidates AS candidate
    JOIN gis.admin_areas AS area
      ON area.id = candidate.admin_area_id
     AND area.boundary_set_id = $3
     AND area.admin_level = 1
    WHERE candidate.indicator_id = $4
      AND candidate.period_year BETWEEN ($5 - 2) AND $6
      AND candidate.extra_dimensions = '{}'::jsonb
),
base AS (
    SELECT
        admin_area_id,
        period_year,
        value,
        id AS source_id,
        data_origin,
        source_name,
        source_database,
        source_table
    FROM ranked_candidates
    WHERE candidate_rank = 1
      AND value > 0
),
history AS (
    SELECT
        base.*,
        count(*) OVER window_3 AS history_count,
        min(period_year) OVER window_3 AS history_min_year,
        max(period_year) OVER window_3 AS history_max_year,
        (exp(avg(ln(value / 100.0)) OVER window_3) * 100.0 - 100.0) AS three_year_growth,
        jsonb_agg(jsonb_build_object(
            'id', source_id,
            'data_origin', data_origin,
            'period_year', period_year,
            'value', value,
            'source_name', source_name,
            'source_database', source_database,
            'source_table', source_table
        )) OVER window_3 AS history_facts
    FROM base
    WINDOW window_3 AS (
        PARTITION BY admin_area_id
        ORDER BY period_year
        ROWS BETWEEN 2 PRECEDING AND CURRENT ROW
    )
),
eligible AS (
    SELECT
        *,
        value - 100.0 AS current_growth
    FROM history
    WHERE period_year BETWEEN $5 AND $6
      AND history_count = $10
      AND history_max_year - history_min_year = $10 - 1
),
normalized AS (
    SELECT
        *,
        percent_rank() OVER (PARTITION BY period_year ORDER BY current_growth) * 100.0 AS current_score,
        percent_rank() OVER (PARTITION BY period_year ORDER BY three_year_growth) * 100.0 AS history_score
    FROM eligible
),
requested AS (
    SELECT *
    FROM history
    WHERE period_year BETWEEN $5 AND $6
)
INSERT INTO gold.derived_indicator_values (
    score_definition_id,
    indicator_id,
    boundary_set_id,
    admin_area_id,
    period_year,
    value,
    unit,
    computation_status,
    components
)
SELECT
    $1,
    $2,
    $3,
    requested.admin_area_id,
    requested.period_year,
    CASE
        WHEN normalized.admin_area_id IS NULL THEN NULL
        ELSE round(($8 * normalized.current_score + $9 * normalized.history_score)::numeric, 4)
    END,
    $7,
    CASE WHEN normalized.admin_area_id IS NULL THEN 'insufficient_data' ELSE 'complete' END,
    jsonb_build_object(
        'current_growth', jsonb_build_object(
            'input_indicator_id', $4,
            'raw_value', requested.value - 100.0,
            'normalized_score', normalized.current_score,
            'weight', $8,
            'source_facts', jsonb_build_array(jsonb_build_object(
                'id', requested.source_id,
                'data_origin', requested.data_origin,
                'period_year', requested.period_year,
                'value', requested.value,
                'source_name', requested.source_name,
                'source_database', requested.source_database,
                'source_table', requested.source_table
            ))
        ),
        'three_year_geometric_growth', jsonb_build_object(
            'input_indicator_id', $4,
            'raw_value', CASE
                WHEN requested.history_count = $10
                 AND requested.history_max_year - requested.history_min_year = $10 - 1
                THEN requested.three_year_growth
                ELSE NULL
            END,
            'normalized_score', normalized.history_score,
            'weight', $9,
            'source_facts', requested.history_facts
        )
    )
FROM requested
LEFT JOIN normalized
  ON normalized.admin_area_id = requested.admin_area_id
 AND normalized.period_year = requested.period_year;
`

const purchasingPowerSQL = `
WITH ranked_candidates AS (
    SELECT
        candidate.*,
        row_number() OVER (
            PARTITION BY candidate.admin_area_id, candidate.indicator_id, candidate.period_year
            ORDER BY candidate.origin_priority, candidate.source_updated_at DESC, candidate.id DESC
        ) AS candidate_rank
    FROM gold.market_indicator_candidates AS candidate
    JOIN gis.admin_areas AS area
      ON area.id = candidate.admin_area_id
     AND area.boundary_set_id = $3
     AND area.admin_level = 1
    WHERE candidate.indicator_id = ANY(ARRAY[$4::bigint, $5::bigint, $6::bigint])
      AND candidate.period_year BETWEEN $7 AND $8
      AND candidate.extra_dimensions = '{}'::jsonb
),
chosen AS (
    SELECT *
    FROM ranked_candidates
    WHERE candidate_rank = 1
),
facts AS (
    SELECT
        admin_area_id,
        period_year,
        max(value) FILTER (WHERE indicator_id = $4) AS grdp_per_capita,
        max(value) FILTER (WHERE indicator_id = $5) AS retail_revenue,
        max(value) FILTER (WHERE indicator_id = $6) AS population,
        COALESCE(jsonb_agg(jsonb_build_object(
            'id', id, 'indicator_id', indicator_id, 'data_origin', data_origin,
            'period_year', period_year, 'value', value, 'source_name', source_name,
            'source_database', source_database, 'source_table', source_table
        )) FILTER (WHERE indicator_id = $4), '[]'::jsonb) AS grdp_facts,
        COALESCE(jsonb_agg(jsonb_build_object(
            'id', id, 'indicator_id', indicator_id, 'data_origin', data_origin,
            'period_year', period_year, 'value', value, 'source_name', source_name,
            'source_database', source_database, 'source_table', source_table
        )) FILTER (WHERE indicator_id = $5), '[]'::jsonb) AS retail_facts,
        COALESCE(jsonb_agg(jsonb_build_object(
            'id', id, 'indicator_id', indicator_id, 'data_origin', data_origin,
            'period_year', period_year, 'value', value, 'source_name', source_name,
            'source_database', source_database, 'source_table', source_table
        )) FILTER (WHERE indicator_id = $6), '[]'::jsonb) AS population_facts
    FROM chosen
    GROUP BY admin_area_id, period_year
),
eligible AS (
    SELECT
        *,
        retail_revenue * $10 / population AS retail_per_capita
    FROM facts
    WHERE grdp_per_capita IS NOT NULL
      AND retail_revenue IS NOT NULL
      AND population > 0
),
normalized AS (
    SELECT
        *,
        percent_rank() OVER (PARTITION BY period_year ORDER BY grdp_per_capita) * 100.0 AS grdp_score,
        percent_rank() OVER (PARTITION BY period_year ORDER BY retail_per_capita) * 100.0 AS retail_score,
        percent_rank() OVER (PARTITION BY period_year ORDER BY population) * 100.0 AS population_score
    FROM eligible
)
INSERT INTO gold.derived_indicator_values (
    score_definition_id,
    indicator_id,
    boundary_set_id,
    admin_area_id,
    period_year,
    value,
    unit,
    computation_status,
    components
)
SELECT
    $1,
    $2,
    $3,
    facts.admin_area_id,
    facts.period_year,
    CASE
        WHEN normalized.admin_area_id IS NULL THEN NULL
        ELSE round(($11 * normalized.grdp_score + $12 * normalized.retail_score + $13 * normalized.population_score)::numeric, 4)
    END,
    $9,
    CASE WHEN normalized.admin_area_id IS NULL THEN 'insufficient_data' ELSE 'complete' END,
    jsonb_build_object(
        'grdp_per_capita', jsonb_build_object(
            'input_indicator_id', $4,
            'raw_value', facts.grdp_per_capita,
            'normalized_score', normalized.grdp_score,
            'weight', $11,
            'source_facts', facts.grdp_facts
        ),
        'retail_per_capita', jsonb_build_object(
            'input_indicator_id', $5,
            'raw_value', CASE WHEN facts.population > 0 THEN facts.retail_revenue * $10 / facts.population ELSE NULL END,
            'normalized_score', normalized.retail_score,
            'weight', $12,
            'source_facts', facts.retail_facts || facts.population_facts
        ),
        'population_scale', jsonb_build_object(
            'input_indicator_id', $6,
            'raw_value', facts.population,
            'normalized_score', normalized.population_score,
            'weight', $13,
            'source_facts', facts.population_facts
        )
    )
FROM facts
LEFT JOIN normalized
  ON normalized.admin_area_id = facts.admin_area_id
 AND normalized.period_year = facts.period_year;
`

// tourismRevenueGrowthSQL chỉ so sánh hai năm liền kề của cùng một phạm vi
// hành chính. Năm không có doanh thu kỳ trước hoặc kỳ trước bằng 0 được giữ lại
// với trạng thái insufficient_data để API không diễn giải sai là tăng trưởng 0%.
const tourismRevenueGrowthSQL = `
WITH ranked_candidates AS (
    SELECT
        candidate.*,
        row_number() OVER (
            PARTITION BY candidate.admin_area_id, candidate.indicator_id, candidate.period_year
            ORDER BY candidate.origin_priority, candidate.source_updated_at DESC, candidate.id DESC
        ) AS candidate_rank
    FROM gold.market_indicator_candidates AS candidate
    JOIN gis.admin_areas AS area
      ON area.id = candidate.admin_area_id
     AND area.boundary_set_id = $3
     AND area.admin_level = 1
    WHERE candidate.indicator_id = $4
      AND candidate.period_year BETWEEN ($5 - 1) AND $6
      AND candidate.extra_dimensions = '{}'::jsonb
),
chosen AS (
    SELECT *
    FROM ranked_candidates
    WHERE candidate_rank = 1
),
requested AS (
    SELECT *
    FROM chosen
    WHERE period_year BETWEEN $5 AND $6
)
INSERT INTO gold.derived_indicator_values (
    score_definition_id,
    indicator_id,
    boundary_set_id,
    admin_area_id,
    period_year,
    value,
    unit,
    computation_status,
    components,
    data_origin
)
SELECT
    $1,
    $2,
    $3,
    current_value.admin_area_id,
    current_value.period_year,
    CASE
        WHEN previous_value.value > 0
        THEN round((((current_value.value / previous_value.value) - 1) * 100)::numeric, 4)
        ELSE NULL
    END,
    $7,
    CASE WHEN previous_value.value > 0 THEN 'complete' ELSE 'insufficient_data' END,
    jsonb_build_object(
        'current_revenue', jsonb_build_object(
            'input_indicator_id', $4,
            'raw_value', current_value.value,
            'normalized_score', NULL,
            'weight', 1,
            'source_facts', jsonb_build_array(jsonb_build_object(
                'id', current_value.id,
                'data_origin', current_value.data_origin,
                'period_year', current_value.period_year,
                'value', current_value.value,
                'source_name', current_value.source_name,
                'source_database', current_value.source_database,
                'source_table', current_value.source_table
            ))
        ),
        'previous_revenue', jsonb_build_object(
            'input_indicator_id', $4,
            'raw_value', previous_value.value,
            'normalized_score', NULL,
            'weight', 1,
            'source_facts', CASE
                WHEN previous_value.id IS NULL THEN '[]'::jsonb
                ELSE jsonb_build_array(jsonb_build_object(
                    'id', previous_value.id,
                    'data_origin', previous_value.data_origin,
                    'period_year', previous_value.period_year,
                    'value', previous_value.value,
                    'source_name', previous_value.source_name,
                    'source_database', previous_value.source_database,
                    'source_table', previous_value.source_table
                ))
            END
        )
    ),
    'derived_metric'
FROM requested AS current_value
LEFT JOIN chosen AS previous_value
  ON previous_value.admin_area_id = current_value.admin_area_id
 AND previous_value.period_year = current_value.period_year - 1;
`

// tourismRevenuePerCapitaSQL đổi doanh thu tỷ đồng thành triệu đồng bằng
// multiplier=1000 rồi chia cho dân số đã chuẩn hóa về đơn vị người.
const tourismRevenuePerCapitaSQL = `
WITH ranked_candidates AS (
    SELECT
        candidate.*,
        row_number() OVER (
            PARTITION BY candidate.admin_area_id, candidate.indicator_id, candidate.period_year
            ORDER BY candidate.origin_priority, candidate.source_updated_at DESC, candidate.id DESC
        ) AS candidate_rank
    FROM gold.market_indicator_candidates AS candidate
    JOIN gis.admin_areas AS area
      ON area.id = candidate.admin_area_id
     AND area.boundary_set_id = $3
     AND area.admin_level = 1
    WHERE candidate.indicator_id = ANY(ARRAY[$4::bigint, $5::bigint])
      AND candidate.period_year BETWEEN $6 AND $7
      AND candidate.extra_dimensions = '{}'::jsonb
),
chosen AS (
    SELECT *
    FROM ranked_candidates
    WHERE candidate_rank = 1
),
facts AS (
    SELECT
        admin_area_id,
        period_year,
        max(value) FILTER (WHERE indicator_id = $4) AS tourism_revenue,
        max(value) FILTER (WHERE indicator_id = $5) AS population,
        COALESCE(jsonb_agg(jsonb_build_object(
            'id', id, 'indicator_id', indicator_id, 'data_origin', data_origin,
            'period_year', period_year, 'value', value, 'source_name', source_name,
            'source_database', source_database, 'source_table', source_table
        )) FILTER (WHERE indicator_id = $4), '[]'::jsonb) AS revenue_facts,
        COALESCE(jsonb_agg(jsonb_build_object(
            'id', id, 'indicator_id', indicator_id, 'data_origin', data_origin,
            'period_year', period_year, 'value', value, 'source_name', source_name,
            'source_database', source_database, 'source_table', source_table
        )) FILTER (WHERE indicator_id = $5), '[]'::jsonb) AS population_facts
    FROM chosen
    GROUP BY admin_area_id, period_year
)
INSERT INTO gold.derived_indicator_values (
    score_definition_id,
    indicator_id,
    boundary_set_id,
    admin_area_id,
    period_year,
    value,
    unit,
    computation_status,
    components,
    data_origin
)
SELECT
    $1,
    $2,
    $3,
    facts.admin_area_id,
    facts.period_year,
    CASE
        WHEN facts.population > 0
        THEN round((facts.tourism_revenue * $9 / facts.population)::numeric, 6)
        ELSE NULL
    END,
    $8,
    CASE WHEN facts.population > 0 THEN 'complete' ELSE 'insufficient_data' END,
    jsonb_build_object(
        'tourism_revenue', jsonb_build_object(
            'input_indicator_id', $4,
            'raw_value', facts.tourism_revenue,
            'normalized_score', NULL,
            'weight', 1,
            'source_facts', facts.revenue_facts
        ),
        'population', jsonb_build_object(
            'input_indicator_id', $5,
            'raw_value', facts.population,
            'normalized_score', NULL,
            'weight', 1,
            'source_facts', facts.population_facts
        )
    ),
    'derived_metric'
FROM facts
WHERE facts.tourism_revenue IS NOT NULL;
`

const tourismMarketScoreSQL = `
WITH ranked_candidates AS (
    SELECT
        candidate.*,
        row_number() OVER (
            PARTITION BY candidate.admin_area_id, candidate.indicator_id, candidate.period_year
            ORDER BY candidate.origin_priority, candidate.source_updated_at DESC, candidate.id DESC
        ) AS candidate_rank
    FROM gold.market_indicator_candidates AS candidate
    JOIN gis.admin_areas AS area
      ON area.id = candidate.admin_area_id
     AND area.boundary_set_id = $3
     AND area.admin_level = 1
    WHERE candidate.indicator_id = ANY(ARRAY[$4::bigint, $5::bigint, $6::bigint])
      AND candidate.period_year BETWEEN $7 AND $8
      AND candidate.extra_dimensions = '{}'::jsonb
),
chosen AS (
    SELECT *
    FROM ranked_candidates
    WHERE candidate_rank = 1
),
facts AS (
    SELECT
        admin_area_id,
        period_year,
        max(value) FILTER (WHERE indicator_id = $4) AS tourism_revenue,
        max(value) FILTER (WHERE indicator_id = $5) AS revenue_growth,
        max(value) FILTER (WHERE indicator_id = $6) AS revenue_per_capita,
        COALESCE(jsonb_agg(jsonb_build_object(
            'id', id, 'indicator_id', indicator_id, 'data_origin', data_origin,
            'period_year', period_year, 'value', value, 'source_name', source_name,
            'source_database', source_database, 'source_table', source_table
        )) FILTER (WHERE indicator_id = $4), '[]'::jsonb) AS revenue_facts,
        COALESCE(jsonb_agg(jsonb_build_object(
            'id', id, 'indicator_id', indicator_id, 'data_origin', data_origin,
            'period_year', period_year, 'value', value, 'source_name', source_name,
            'source_database', source_database, 'source_table', source_table
        )) FILTER (WHERE indicator_id = $5), '[]'::jsonb) AS growth_facts,
        COALESCE(jsonb_agg(jsonb_build_object(
            'id', id, 'indicator_id', indicator_id, 'data_origin', data_origin,
            'period_year', period_year, 'value', value, 'source_name', source_name,
            'source_database', source_database, 'source_table', source_table
        )) FILTER (WHERE indicator_id = $6), '[]'::jsonb) AS per_capita_facts
    FROM chosen
    GROUP BY admin_area_id, period_year
),
eligible AS (
    SELECT *
    FROM facts
    WHERE tourism_revenue IS NOT NULL
      AND revenue_growth IS NOT NULL
      AND revenue_per_capita IS NOT NULL
),
normalized AS (
    SELECT
        *,
        percent_rank() OVER (PARTITION BY period_year ORDER BY tourism_revenue) * 100.0 AS revenue_score,
        percent_rank() OVER (PARTITION BY period_year ORDER BY revenue_growth) * 100.0 AS growth_score,
        percent_rank() OVER (PARTITION BY period_year ORDER BY revenue_per_capita) * 100.0 AS per_capita_score
    FROM eligible
)
INSERT INTO gold.derived_indicator_values (
    score_definition_id,
    indicator_id,
    boundary_set_id,
    admin_area_id,
    period_year,
    value,
    unit,
    computation_status,
    components
)
SELECT
    $1,
    $2,
    $3,
    facts.admin_area_id,
    facts.period_year,
    CASE
        WHEN normalized.admin_area_id IS NULL THEN NULL
        ELSE round(($10 * normalized.revenue_score + $11 * normalized.growth_score + $12 * normalized.per_capita_score)::numeric, 4)
    END,
    $9,
    CASE WHEN normalized.admin_area_id IS NULL THEN 'insufficient_data' ELSE 'complete' END,
    jsonb_build_object(
        'revenue_scale', jsonb_build_object(
            'input_indicator_id', $4,
            'raw_value', facts.tourism_revenue,
            'normalized_score', normalized.revenue_score,
            'weight', $10,
            'source_facts', facts.revenue_facts
        ),
        'revenue_growth', jsonb_build_object(
            'input_indicator_id', $5,
            'raw_value', facts.revenue_growth,
            'normalized_score', normalized.growth_score,
            'weight', $11,
            'source_facts', facts.growth_facts
        ),
        'revenue_per_capita', jsonb_build_object(
            'input_indicator_id', $6,
            'raw_value', facts.revenue_per_capita,
            'normalized_score', normalized.per_capita_score,
            'weight', $12,
            'source_facts', facts.per_capita_facts
        )
    )
FROM facts
LEFT JOIN normalized
  ON normalized.admin_area_id = facts.admin_area_id
 AND normalized.period_year = facts.period_year
WHERE facts.tourism_revenue IS NOT NULL;
`

// freightVolumePerCapitaSQL dùng freight_volume đã được chuẩn hóa từ nghìn tấn
// sang tấn ở bước build Gold, vì vậy multiplier hiện là 1.
const freightVolumePerCapitaSQL = `
WITH ranked_candidates AS (
    SELECT
        candidate.*,
        row_number() OVER (
            PARTITION BY candidate.admin_area_id, candidate.indicator_id, candidate.period_year
            ORDER BY candidate.origin_priority, candidate.source_updated_at DESC, candidate.id DESC
        ) AS candidate_rank
    FROM gold.market_indicator_candidates AS candidate
    JOIN gis.admin_areas AS area
      ON area.id = candidate.admin_area_id
     AND area.boundary_set_id = $3
     AND area.admin_level = 1
    WHERE candidate.indicator_id = ANY(ARRAY[$4::bigint, $5::bigint])
      AND candidate.period_year BETWEEN $6 AND $7
      AND candidate.extra_dimensions = '{}'::jsonb
),
chosen AS (
    SELECT *
    FROM ranked_candidates
    WHERE candidate_rank = 1
),
facts AS (
    SELECT
        admin_area_id,
        period_year,
        max(value) FILTER (WHERE indicator_id = $4) AS freight_volume,
        max(value) FILTER (WHERE indicator_id = $5) AS population,
        COALESCE(jsonb_agg(jsonb_build_object(
            'id', id, 'indicator_id', indicator_id, 'data_origin', data_origin,
            'period_year', period_year, 'value', value, 'source_name', source_name,
            'source_database', source_database, 'source_table', source_table
        )) FILTER (WHERE indicator_id = $4), '[]'::jsonb) AS freight_facts,
        COALESCE(jsonb_agg(jsonb_build_object(
            'id', id, 'indicator_id', indicator_id, 'data_origin', data_origin,
            'period_year', period_year, 'value', value, 'source_name', source_name,
            'source_database', source_database, 'source_table', source_table
        )) FILTER (WHERE indicator_id = $5), '[]'::jsonb) AS population_facts
    FROM chosen
    GROUP BY admin_area_id, period_year
)
INSERT INTO gold.derived_indicator_values (
    score_definition_id,
    indicator_id,
    boundary_set_id,
    admin_area_id,
    period_year,
    value,
    unit,
    computation_status,
    components,
    data_origin
)
SELECT
    $1,
    $2,
    $3,
    facts.admin_area_id,
    facts.period_year,
    CASE
        WHEN facts.population > 0
        THEN round((facts.freight_volume * $9 / facts.population)::numeric, 6)
        ELSE NULL
    END,
    $8,
    CASE WHEN facts.population > 0 THEN 'complete' ELSE 'insufficient_data' END,
    jsonb_build_object(
        'freight_volume', jsonb_build_object(
            'input_indicator_id', $4,
            'raw_value', facts.freight_volume,
            'normalized_score', NULL,
            'weight', 1,
            'source_facts', facts.freight_facts
        ),
        'population', jsonb_build_object(
            'input_indicator_id', $5,
            'raw_value', facts.population,
            'normalized_score', NULL,
            'weight', 1,
            'source_facts', facts.population_facts
        )
    ),
    'derived_metric'
FROM facts
WHERE facts.freight_volume IS NOT NULL;
`

const logisticsActivityScoreSQL = `
WITH ranked_candidates AS (
    SELECT
        candidate.*,
        row_number() OVER (
            PARTITION BY candidate.admin_area_id, candidate.indicator_id, candidate.period_year
            ORDER BY candidate.origin_priority, candidate.source_updated_at DESC, candidate.id DESC
        ) AS candidate_rank
    FROM gold.market_indicator_candidates AS candidate
    JOIN gis.admin_areas AS area
      ON area.id = candidate.admin_area_id
     AND area.boundary_set_id = $3
     AND area.admin_level = 1
    WHERE candidate.indicator_id = ANY(ARRAY[$4::bigint, $5::bigint])
      AND candidate.period_year BETWEEN $6 AND $7
      AND candidate.extra_dimensions = '{}'::jsonb
),
chosen AS (
    SELECT *
    FROM ranked_candidates
    WHERE candidate_rank = 1
),
facts AS (
    SELECT
        admin_area_id,
        period_year,
        max(value) FILTER (WHERE indicator_id = $4) AS freight_volume,
        max(value) FILTER (WHERE indicator_id = $5) AS freight_per_capita,
        COALESCE(jsonb_agg(jsonb_build_object(
            'id', id, 'indicator_id', indicator_id, 'data_origin', data_origin,
            'period_year', period_year, 'value', value, 'source_name', source_name,
            'source_database', source_database, 'source_table', source_table
        )) FILTER (WHERE indicator_id = $4), '[]'::jsonb) AS freight_facts,
        COALESCE(jsonb_agg(jsonb_build_object(
            'id', id, 'indicator_id', indicator_id, 'data_origin', data_origin,
            'period_year', period_year, 'value', value, 'source_name', source_name,
            'source_database', source_database, 'source_table', source_table
        )) FILTER (WHERE indicator_id = $5), '[]'::jsonb) AS per_capita_facts
    FROM chosen
    GROUP BY admin_area_id, period_year
),
eligible AS (
    SELECT *
    FROM facts
    WHERE freight_volume IS NOT NULL
      AND freight_per_capita IS NOT NULL
),
normalized AS (
    SELECT
        *,
        percent_rank() OVER (PARTITION BY period_year ORDER BY freight_volume) * 100.0 AS freight_score,
        percent_rank() OVER (PARTITION BY period_year ORDER BY freight_per_capita) * 100.0 AS per_capita_score
    FROM eligible
)
INSERT INTO gold.derived_indicator_values (
    score_definition_id,
    indicator_id,
    boundary_set_id,
    admin_area_id,
    period_year,
    value,
    unit,
    computation_status,
    components
)
SELECT
    $1,
    $2,
    $3,
    facts.admin_area_id,
    facts.period_year,
    CASE
        WHEN normalized.admin_area_id IS NULL THEN NULL
        ELSE round(($9 * normalized.freight_score + $10 * normalized.per_capita_score)::numeric, 4)
    END,
    $8,
    CASE WHEN normalized.admin_area_id IS NULL THEN 'insufficient_data' ELSE 'complete' END,
    jsonb_build_object(
        'freight_scale', jsonb_build_object(
            'input_indicator_id', $4,
            'raw_value', facts.freight_volume,
            'normalized_score', normalized.freight_score,
            'weight', $9,
            'source_facts', facts.freight_facts
        ),
        'freight_per_capita', jsonb_build_object(
            'input_indicator_id', $5,
            'raw_value', facts.freight_per_capita,
            'normalized_score', normalized.per_capita_score,
            'weight', $10,
            'source_facts', facts.per_capita_facts
        )
    )
FROM facts
LEFT JOIN normalized
  ON normalized.admin_area_id = facts.admin_area_id
 AND normalized.period_year = facts.period_year
WHERE facts.freight_volume IS NOT NULL;
`
