ALTER TABLE gis.osm_import_runs
    ADD COLUMN processor_version text NOT NULL
    DEFAULT 'osm-selected-features-v1';

ALTER TABLE gis.osm_import_runs
    DROP CONSTRAINT osm_import_runs_snapshot_unique;

ALTER TABLE gis.osm_import_runs
    ADD CONSTRAINT osm_import_runs_processor_version_not_blank
        CHECK (char_length(btrim(processor_version)) > 0),
    ADD CONSTRAINT osm_import_runs_snapshot_processor_unique
        UNIQUE (
            source_id,
            boundary_set_id,
            source_sha256,
            processor_version
        );

COMMENT ON COLUMN gis.osm_import_runs.processor_version IS
    'Version of the Flex selection and normalization logic; bump it to reprocess the same PBF safely.';
