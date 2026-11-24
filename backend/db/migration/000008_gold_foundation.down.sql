DROP TABLE IF EXISTS gold.indicator_values;

ALTER TABLE catalog.dataset_indicators
DROP CONSTRAINT IF EXISTS dataset_indicators_id_indicator_unique;

DROP SCHEMA IF EXISTS gold;