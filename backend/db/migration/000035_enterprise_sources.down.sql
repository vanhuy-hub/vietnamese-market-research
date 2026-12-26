BEGIN;

-- Rollback is safe only when all source records can be reconstructed
-- entirely from legacy canonical columns. Export/reconcile first if any
-- multi-source membership or divergent source metadata has been added.
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM business.enterprises e
        WHERE NOT EXISTS (
            SELECT 1 FROM business.enterprise_sources s
            WHERE s.enterprise_id = e.id AND s.source = e.source
                  AND s.source_key = e.source_key
        )
    ) OR EXISTS (
        SELECT 1
        FROM business.enterprise_sources s
        JOIN business.enterprises e ON e.id = s.enterprise_id
        WHERE s.source IS DISTINCT FROM e.source
           OR s.source_key IS DISTINCT FROM e.source_key
           OR s.source_file IS DISTINCT FROM e.source_file
           OR s.source_sha256 IS DISTINCT FROM e.source_sha256
           OR s.import_snapshot_at IS DISTINCT FROM e.import_snapshot_at
           OR s.raw_data IS DISTINCT FROM e.raw_data
           OR s.name IS DISTINCT FROM e.name
           OR s.tax_code IS DISTINCT FROM e.tax_code
           OR s.industry_code IS DISTINCT FROM e.industry_code
           OR s.industry_name IS DISTINCT FROM e.industry_name
           OR s.industry_group IS DISTINCT FROM e.industry_group
           OR s.office_address IS DISTINCT FROM e.office_address
    ) THEN
        RAISE EXCEPTION 'Migration 35 rollback would lose source membership or metadata; export and reconcile explicitly first';
    END IF;
END $$;

DROP TABLE business.enterprise_sources;
DROP TABLE business.enterprise_catalogs;
ALTER TABLE business.enterprises
    DROP CONSTRAINT enterprises_canonical_source_key_unique;
COMMENT ON COLUMN business.enterprises.source IS NULL;
COMMIT;
