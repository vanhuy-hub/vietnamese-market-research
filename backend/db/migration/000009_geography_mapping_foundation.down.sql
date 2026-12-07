DROP TABLE IF EXISTS catalog.geography_mappings;

DROP FUNCTION IF EXISTS catalog.normalize_geo_name(text);

DROP INDEX IF EXISTS catalog.datasets_geography_boundary_set_idx;

ALTER TABLE catalog.datasets
DROP COLUMN IF EXISTS geography_boundary_set_id;

ALTER TABLE catalog.datasets
DROP CONSTRAINT IF EXISTS datasets_id_source_unique;