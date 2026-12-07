DROP VIEW IF EXISTS gold.market_indicator_candidates;

CREATE VIEW gold.market_indicator_candidates AS
SELECT
    fact.id,
    fact.admin_area_id,
    fact.indicator_id,
    fact.period_year,
    fact.value,
    fact.unit,
    fact.extra_dimensions,

    dataset.id AS dataset_id,
    source.name AS source_name,
    dataset.source_database,
    dataset.source_table,

    COALESCE(
        import_run.completed_at,
        fact.updated_at
    ) AS source_updated_at,

    0::smallint AS origin_priority,
    'direct'::text AS data_origin,

    NULL::text AS crosswalk_code,
    NULL::text AS aggregation_method,
    NULL::integer AS rule_version,
    NULL::integer AS source_area_count,
    NULL::integer AS expected_source_area_count

FROM gold.indicator_values AS fact

JOIN silver.observations AS observation
    ON observation.id = fact.source_observation_id

JOIN silver.import_runs AS import_run
    ON import_run.id = observation.import_run_id
   AND import_run.dataset_id = observation.dataset_id

JOIN catalog.dataset_indicators AS dataset_indicator
    ON dataset_indicator.id = fact.dataset_indicator_id
   AND dataset_indicator.indicator_id = fact.indicator_id
   AND dataset_indicator.dataset_id = observation.dataset_id

JOIN catalog.datasets AS dataset
    ON dataset.id = dataset_indicator.dataset_id

JOIN catalog.sources AS source
    ON source.id = dataset.source_id

WHERE fact.admin_area_id IS NOT NULL
  AND fact.period_year IS NOT NULL
  AND fact.value IS NOT NULL
  AND fact.geography_status = 'resolved'
  AND import_run.status = 'completed'
  AND dataset.is_active = true

UNION ALL

SELECT
    harmonized.id,
    harmonized.target_admin_area_id AS admin_area_id,
    harmonized.indicator_id,
    harmonized.period_year,
    harmonized.value,
    harmonized.unit,
    harmonized.extra_dimensions,

    NULL::bigint AS dataset_id,
    ('Harmonized: ' || crosswalk.name)::text AS source_name,
    'gold'::text AS source_database,
    'harmonized_indicator_values'::text AS source_table,

    harmonized.updated_at AS source_updated_at,

    1::smallint AS origin_priority,
    harmonized.data_origin,

    crosswalk.code AS crosswalk_code,
    aggregation_rule.method AS aggregation_method,
    harmonized.rule_version,
    harmonized.source_area_count,
    harmonized.expected_source_area_count

FROM gold.harmonized_indicator_values AS harmonized

JOIN gis.admin_area_crosswalk_sets AS crosswalk
    ON crosswalk.id = harmonized.crosswalk_set_id

JOIN catalog.indicator_aggregation_rules AS aggregation_rule
    ON aggregation_rule.id = harmonized.aggregation_rule_id
   AND aggregation_rule.indicator_id = harmonized.indicator_id

WHERE harmonized.computation_status = 'complete'
  AND harmonized.value IS NOT NULL;

COMMENT ON VIEW gold.market_indicator_candidates IS
    'Direct and harmonized Market facts with provenance; lower origin_priority wins before snapshot recency.';
