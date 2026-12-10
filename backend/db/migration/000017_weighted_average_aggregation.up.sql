-- Phase 2 needs a population-weighted aggregation for per-capita GRDP:
--   sum(grdp_per_capita_i * population_i) / sum(population_i)
-- A plain SUM or arithmetic AVG would be statistically incorrect.
ALTER TABLE catalog.indicator_aggregation_rules
    DROP CONSTRAINT indicator_aggregation_rules_method_check,
    DROP CONSTRAINT indicator_aggregation_rules_dependencies_check;

ALTER TABLE catalog.indicator_aggregation_rules
    ADD COLUMN weight_indicator_id bigint
        REFERENCES catalog.indicators(id)
        ON DELETE RESTRICT;

ALTER TABLE catalog.indicator_aggregation_rules
    ADD CONSTRAINT indicator_aggregation_rules_method_check
        CHECK (method IN ('sum', 'ratio', 'weighted_average', 'unsupported')),
    ADD CONSTRAINT indicator_aggregation_rules_dependencies_check
        CHECK (
            (
                method = 'sum'
                AND numerator_indicator_id IS NULL
                AND denominator_indicator_id IS NULL
                AND weight_indicator_id IS NULL
                AND unsupported_reason IS NULL
            )
            OR
            (
                method = 'ratio'
                AND numerator_indicator_id IS NOT NULL
                AND denominator_indicator_id IS NOT NULL
                AND numerator_indicator_id <> denominator_indicator_id
                AND weight_indicator_id IS NULL
                AND unsupported_reason IS NULL
            )
            OR
            (
                method = 'weighted_average'
                AND numerator_indicator_id IS NULL
                AND denominator_indicator_id IS NULL
                AND weight_indicator_id IS NOT NULL
                AND weight_indicator_id <> indicator_id
                AND unsupported_reason IS NULL
            )
            OR
            (
                method = 'unsupported'
                AND numerator_indicator_id IS NULL
                AND denominator_indicator_id IS NULL
                AND weight_indicator_id IS NULL
                AND unsupported_reason IS NOT NULL
            )
        );

ALTER TABLE gold.harmonized_indicator_value_inputs
    DROP CONSTRAINT harmonized_indicator_value_inputs_role_check;

ALTER TABLE gold.harmonized_indicator_value_inputs
    ADD CONSTRAINT harmonized_indicator_value_inputs_role_check
        CHECK (input_role IN ('value', 'weight', 'numerator', 'denominator'));
