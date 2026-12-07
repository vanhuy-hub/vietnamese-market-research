-- Rules describe how an indicator can be converted from source provinces to
-- a target province. Raw Gold facts remain untouched; computed values live in
-- a separate table with explicit lineage.
CREATE TABLE catalog.indicator_aggregation_rules (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,

    indicator_id bigint NOT NULL UNIQUE
        REFERENCES catalog.indicators(id)
        ON DELETE RESTRICT,

    method text NOT NULL,

    numerator_indicator_id bigint
        REFERENCES catalog.indicators(id)
        ON DELETE RESTRICT,

    denominator_indicator_id bigint
        REFERENCES catalog.indicators(id)
        ON DELETE RESTRICT,

    multiplier numeric NOT NULL DEFAULT 1,
    rule_version integer NOT NULL,

    methodology_url text,
    unsupported_reason text,
    metadata jsonb NOT NULL DEFAULT '{}'::jsonb,
    is_active boolean NOT NULL DEFAULT true,

    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT indicator_aggregation_rules_id_indicator_unique
        UNIQUE (id, indicator_id),

    CONSTRAINT indicator_aggregation_rules_method_check
        CHECK (method IN ('sum', 'ratio', 'unsupported')),

    CONSTRAINT indicator_aggregation_rules_multiplier_check
        CHECK (multiplier > 0),

    CONSTRAINT indicator_aggregation_rules_version_check
        CHECK (rule_version > 0),

    CONSTRAINT indicator_aggregation_rules_methodology_url_check
        CHECK (
            methodology_url IS NULL
            OR char_length(btrim(methodology_url)) > 0
        ),

    CONSTRAINT indicator_aggregation_rules_unsupported_reason_check
        CHECK (
            unsupported_reason IS NULL
            OR char_length(btrim(unsupported_reason)) > 0
        ),

    CONSTRAINT indicator_aggregation_rules_metadata_check
        CHECK (jsonb_typeof(metadata) = 'object'),

    CONSTRAINT indicator_aggregation_rules_dependencies_check
        CHECK (
            (
                method = 'sum'
                AND numerator_indicator_id IS NULL
                AND denominator_indicator_id IS NULL
                AND unsupported_reason IS NULL
            )
            OR
            (
                method = 'ratio'
                AND numerator_indicator_id IS NOT NULL
                AND denominator_indicator_id IS NOT NULL
                AND numerator_indicator_id <> denominator_indicator_id
                AND unsupported_reason IS NULL
            )
            OR
            (
                method = 'unsupported'
                AND numerator_indicator_id IS NULL
                AND denominator_indicator_id IS NULL
                AND unsupported_reason IS NOT NULL
            )
        )
);


CREATE TABLE gold.harmonized_indicator_values (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,

    crosswalk_set_id bigint NOT NULL,
    source_boundary_set_id bigint NOT NULL,
    target_boundary_set_id bigint NOT NULL,

    target_admin_area_id bigint NOT NULL,
    indicator_id bigint NOT NULL
        REFERENCES catalog.indicators(id)
        ON DELETE RESTRICT,

    aggregation_rule_id bigint NOT NULL,
    rule_version integer NOT NULL,

    period_year smallint NOT NULL,
    value numeric,
    unit text NOT NULL,
    extra_dimensions jsonb NOT NULL DEFAULT '{}'::jsonb,

    source_area_count integer NOT NULL,
    expected_source_area_count integer NOT NULL,
    computation_status text NOT NULL,
    data_origin text NOT NULL DEFAULT 'harmonized',

    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT harmonized_indicator_values_crosswalk_scope_fk
        FOREIGN KEY (
            crosswalk_set_id,
            source_boundary_set_id,
            target_boundary_set_id
        )
        REFERENCES gis.admin_area_crosswalk_sets (
            id,
            source_boundary_set_id,
            target_boundary_set_id
        )
        ON DELETE RESTRICT,

    CONSTRAINT harmonized_indicator_values_target_area_fk
        FOREIGN KEY (
            target_admin_area_id,
            target_boundary_set_id
        )
        REFERENCES gis.admin_areas (id, boundary_set_id)
        ON DELETE RESTRICT,

    CONSTRAINT harmonized_indicator_values_rule_indicator_fk
        FOREIGN KEY (aggregation_rule_id, indicator_id)
        REFERENCES catalog.indicator_aggregation_rules (id, indicator_id)
        ON DELETE RESTRICT,

    CONSTRAINT harmonized_indicator_values_business_unique
        UNIQUE (
            crosswalk_set_id,
            target_admin_area_id,
            indicator_id,
            period_year,
            extra_dimensions
        ),

    CONSTRAINT harmonized_indicator_values_period_year_check
        CHECK (period_year BETWEEN 1800 AND 2200),

    CONSTRAINT harmonized_indicator_values_rule_version_check
        CHECK (rule_version > 0),

    CONSTRAINT harmonized_indicator_values_unit_not_blank_check
        CHECK (char_length(btrim(unit)) > 0),

    CONSTRAINT harmonized_indicator_values_dimensions_check
        CHECK (jsonb_typeof(extra_dimensions) = 'object'),

    CONSTRAINT harmonized_indicator_values_source_count_check
        CHECK (
            source_area_count >= 0
            AND expected_source_area_count > 0
            AND source_area_count <= expected_source_area_count
        ),

    CONSTRAINT harmonized_indicator_values_status_check
        CHECK (computation_status IN ('complete', 'incomplete', 'blocked')),

    CONSTRAINT harmonized_indicator_values_value_status_check
        CHECK (
            (
                computation_status = 'complete'
                AND value IS NOT NULL
            )
            OR
            (
                computation_status IN ('incomplete', 'blocked')
                AND value IS NULL
            )
        ),

    CONSTRAINT harmonized_indicator_values_origin_check
        CHECK (data_origin = 'harmonized')
);


CREATE TABLE gold.harmonized_indicator_value_inputs (
    harmonized_value_id bigint NOT NULL
        REFERENCES gold.harmonized_indicator_values(id)
        ON DELETE CASCADE,

    source_indicator_value_id bigint NOT NULL
        REFERENCES gold.indicator_values(id)
        ON DELETE RESTRICT,

    input_role text NOT NULL,

    created_at timestamptz NOT NULL DEFAULT now(),

    PRIMARY KEY (
        harmonized_value_id,
        source_indicator_value_id,
        input_role
    ),

    CONSTRAINT harmonized_indicator_value_inputs_role_check
        CHECK (input_role IN ('value', 'numerator', 'denominator'))
);


CREATE INDEX harmonized_indicator_values_area_period_idx
    ON gold.harmonized_indicator_values (
        target_admin_area_id,
        indicator_id,
        period_year
    );

CREATE INDEX harmonized_indicator_values_indicator_period_idx
    ON gold.harmonized_indicator_values (
        indicator_id,
        period_year,
        target_admin_area_id
    );

CREATE INDEX harmonized_indicator_values_complete_idx
    ON gold.harmonized_indicator_values (
        crosswalk_set_id,
        indicator_id,
        period_year
    )
    WHERE computation_status = 'complete';

CREATE INDEX harmonized_indicator_value_inputs_source_idx
    ON gold.harmonized_indicator_value_inputs (
        source_indicator_value_id,
        harmonized_value_id
    );


-- Shared Market read model. Direct source facts have higher priority than
-- harmonized facts, so official data published directly for the 34-province
-- boundary automatically replaces the historical fallback.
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
    'direct'::text AS data_origin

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

    0::bigint AS dataset_id,
    ('Harmonized: ' || crosswalk.name)::text AS source_name,
    'gold'::text AS source_database,
    'harmonized_indicator_values'::text AS source_table,

    harmonized.updated_at AS source_updated_at,

    1::smallint AS origin_priority,
    harmonized.data_origin

FROM gold.harmonized_indicator_values AS harmonized

JOIN gis.admin_area_crosswalk_sets AS crosswalk
    ON crosswalk.id = harmonized.crosswalk_set_id

WHERE harmonized.computation_status = 'complete'
  AND harmonized.value IS NOT NULL;


COMMENT ON TABLE catalog.indicator_aggregation_rules IS
    'Reviewed rules for harmonizing indicators across administrative boundary versions.';

COMMENT ON TABLE gold.harmonized_indicator_values IS
    'Computed indicator values for target boundaries; raw source facts remain in gold.indicator_values.';

COMMENT ON TABLE gold.harmonized_indicator_value_inputs IS
    'Raw Gold facts that contributed to a harmonized value.';

COMMENT ON VIEW gold.market_indicator_candidates IS
    'Direct and harmonized Market facts; lower origin_priority wins before snapshot recency.';
