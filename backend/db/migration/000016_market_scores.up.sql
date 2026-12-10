-- Derived decision-support scores are kept separate from official Gold facts.
-- The definition is versioned and each output preserves its source lineage.
CREATE TABLE catalog.market_score_definitions (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    indicator_id bigint NOT NULL
        REFERENCES catalog.indicators(id)
        ON DELETE RESTRICT,
    definition_version integer NOT NULL,
    method text NOT NULL,
    definition jsonb NOT NULL,
    is_active boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT market_score_definitions_id_indicator_unique
        UNIQUE (id, indicator_id),
    CONSTRAINT market_score_definitions_indicator_version_unique
        UNIQUE (indicator_id, definition_version),
    CONSTRAINT market_score_definitions_version_check
        CHECK (definition_version > 0),
    CONSTRAINT market_score_definitions_method_check
        CHECK (method = 'weighted_percentile'),
    CONSTRAINT market_score_definitions_definition_check
        CHECK (jsonb_typeof(definition) = 'object')
);

CREATE UNIQUE INDEX market_score_definitions_one_active_idx
    ON catalog.market_score_definitions (indicator_id)
    WHERE is_active;

CREATE TABLE gold.derived_indicator_values (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    score_definition_id bigint NOT NULL,
    indicator_id bigint NOT NULL,
    boundary_set_id bigint NOT NULL
        REFERENCES gis.boundary_sets(id)
        ON DELETE RESTRICT,
    admin_area_id bigint NOT NULL,
    period_year smallint NOT NULL,
    value numeric,
    unit text NOT NULL,
    computation_status text NOT NULL,
    components jsonb NOT NULL DEFAULT '{}'::jsonb,
    data_origin text NOT NULL DEFAULT 'derived_score',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT derived_indicator_values_definition_indicator_fk
        FOREIGN KEY (score_definition_id, indicator_id)
        REFERENCES catalog.market_score_definitions (id, indicator_id)
        ON DELETE RESTRICT,
    CONSTRAINT derived_indicator_values_area_boundary_fk
        FOREIGN KEY (admin_area_id, boundary_set_id)
        REFERENCES gis.admin_areas (id, boundary_set_id)
        ON DELETE RESTRICT,
    CONSTRAINT derived_indicator_values_business_unique
        UNIQUE (score_definition_id, admin_area_id, period_year),
    CONSTRAINT derived_indicator_values_year_check
        CHECK (period_year BETWEEN 1800 AND 2200),
    CONSTRAINT derived_indicator_values_unit_check
        CHECK (char_length(btrim(unit)) > 0),
    CONSTRAINT derived_indicator_values_status_check
        CHECK (computation_status IN ('complete', 'insufficient_data')),
    CONSTRAINT derived_indicator_values_value_status_check
        CHECK (
            (computation_status = 'complete' AND value IS NOT NULL)
            OR
            (computation_status = 'insufficient_data' AND value IS NULL)
        ),
    CONSTRAINT derived_indicator_values_components_check
        CHECK (jsonb_typeof(components) = 'object'),
    CONSTRAINT derived_indicator_values_origin_check
        CHECK (data_origin = 'derived_score')
);

CREATE TABLE gold.derived_indicator_value_inputs (
    derived_value_id bigint NOT NULL
        REFERENCES gold.derived_indicator_values(id)
        ON DELETE CASCADE,
    input_indicator_id bigint NOT NULL
        REFERENCES catalog.indicators(id)
        ON DELETE RESTRICT,
    input_role text NOT NULL,
    source_facts jsonb NOT NULL,
    raw_value numeric,
    normalized_score numeric,
    weight numeric NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),

    PRIMARY KEY (derived_value_id, input_role),
    CONSTRAINT derived_indicator_value_inputs_role_check
        CHECK (char_length(btrim(input_role)) > 0),
    CONSTRAINT derived_indicator_value_inputs_facts_check
        CHECK (jsonb_typeof(source_facts) = 'array'),
    CONSTRAINT derived_indicator_value_inputs_score_check
        CHECK (normalized_score IS NULL OR normalized_score BETWEEN 0 AND 100),
    CONSTRAINT derived_indicator_value_inputs_weight_check
        CHECK (weight > 0 AND weight <= 1)
);

CREATE INDEX derived_indicator_values_area_period_idx
    ON gold.derived_indicator_values (admin_area_id, indicator_id, period_year);

CREATE INDEX derived_indicator_values_boundary_period_idx
    ON gold.derived_indicator_values (boundary_set_id, indicator_id, period_year);

CREATE INDEX derived_indicator_value_inputs_indicator_idx
    ON gold.derived_indicator_value_inputs (input_indicator_id, derived_value_id);

-- Keep the existing Market read model as the single API entry point. Derived
-- values have lower priority than official direct/harmonized facts and carry
-- an explicit data_origin, so clients can display the correct provenance.
CREATE OR REPLACE VIEW gold.market_indicator_candidates AS
SELECT
    fact.id, fact.admin_area_id, fact.indicator_id, fact.period_year,
    fact.value, fact.unit, fact.extra_dimensions,
    dataset.id AS dataset_id, source.name AS source_name,
    dataset.source_database, dataset.source_table,
    COALESCE(import_run.completed_at, fact.updated_at) AS source_updated_at,
    0::smallint AS origin_priority, 'direct'::text AS data_origin,
    NULL::text AS crosswalk_code, NULL::text AS aggregation_method,
    NULL::integer AS rule_version, NULL::integer AS source_area_count,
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
JOIN catalog.datasets AS dataset ON dataset.id = dataset_indicator.dataset_id
JOIN catalog.sources AS source ON source.id = dataset.source_id
WHERE fact.admin_area_id IS NOT NULL
  AND fact.period_year IS NOT NULL
  AND fact.value IS NOT NULL
  AND fact.geography_status = 'resolved'
  AND import_run.status = 'completed'
  AND dataset.is_active = true

UNION ALL

SELECT
    harmonized.id, harmonized.target_admin_area_id, harmonized.indicator_id,
    harmonized.period_year, harmonized.value, harmonized.unit,
    harmonized.extra_dimensions,
    NULL::bigint AS dataset_id,
    ('Harmonized: ' || crosswalk.name)::text AS source_name,
    'gold'::text AS source_database,
    'harmonized_indicator_values'::text AS source_table,
    harmonized.updated_at AS source_updated_at,
    1::smallint AS origin_priority, harmonized.data_origin,
    crosswalk.code AS crosswalk_code,
    aggregation_rule.method AS aggregation_method,
    harmonized.rule_version, harmonized.source_area_count,
    harmonized.expected_source_area_count
FROM gold.harmonized_indicator_values AS harmonized
JOIN gis.admin_area_crosswalk_sets AS crosswalk
  ON crosswalk.id = harmonized.crosswalk_set_id
JOIN catalog.indicator_aggregation_rules AS aggregation_rule
  ON aggregation_rule.id = harmonized.aggregation_rule_id
 AND aggregation_rule.indicator_id = harmonized.indicator_id
WHERE harmonized.computation_status = 'complete'
  AND harmonized.value IS NOT NULL

UNION ALL

SELECT
    derived.id, derived.admin_area_id, derived.indicator_id,
    derived.period_year, derived.value, derived.unit,
    '{}'::jsonb AS extra_dimensions,
    NULL::bigint AS dataset_id,
    ('Derived score v' || definition.definition_version)::text AS source_name,
    'gold'::text AS source_database,
    'derived_indicator_values'::text AS source_table,
    derived.updated_at AS source_updated_at,
    2::smallint AS origin_priority, derived.data_origin,
    NULL::text AS crosswalk_code,
    definition.method AS aggregation_method,
    definition.definition_version AS rule_version,
    NULL::integer AS source_area_count,
    NULL::integer AS expected_source_area_count
FROM gold.derived_indicator_values AS derived
JOIN catalog.market_score_definitions AS definition
  ON definition.id = derived.score_definition_id
 AND definition.indicator_id = derived.indicator_id
WHERE derived.computation_status = 'complete'
  AND derived.value IS NOT NULL
  AND definition.is_active = true;
