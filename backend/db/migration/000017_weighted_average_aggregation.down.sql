-- Computed rows using the removed method cannot remain attached to a rule
-- whose meaning is changed during rollback.
DELETE FROM gold.harmonized_indicator_values AS value
USING catalog.indicator_aggregation_rules AS rule
WHERE value.aggregation_rule_id = rule.id
  AND rule.method = 'weighted_average';

ALTER TABLE gold.harmonized_indicator_value_inputs
    DROP CONSTRAINT harmonized_indicator_value_inputs_role_check;

ALTER TABLE gold.harmonized_indicator_value_inputs
    ADD CONSTRAINT harmonized_indicator_value_inputs_role_check
        CHECK (input_role IN ('value', 'numerator', 'denominator'));

ALTER TABLE catalog.indicator_aggregation_rules
    DROP CONSTRAINT indicator_aggregation_rules_method_check,
    DROP CONSTRAINT indicator_aggregation_rules_dependencies_check;

UPDATE catalog.indicator_aggregation_rules
SET
    method = 'unsupported',
    unsupported_reason = 'Weighted-average aggregation requires migration 000017.',
    weight_indicator_id = NULL,
    updated_at = now()
WHERE method = 'weighted_average';

ALTER TABLE catalog.indicator_aggregation_rules
    DROP COLUMN weight_indicator_id;

ALTER TABLE catalog.indicator_aggregation_rules
    ADD CONSTRAINT indicator_aggregation_rules_method_check
        CHECK (method IN ('sum', 'ratio', 'unsupported')),
    ADD CONSTRAINT indicator_aggregation_rules_dependencies_check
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
        );
