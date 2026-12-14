-- The product's two administrative views use the requested 30 Jun / 1 Jul
-- cutover. Keep the original dataset metadata unchanged (e.g. vintage 2024).
CREATE VIEW gis.boundary_periods AS
SELECT b.id, b.code, b.name, b.source_name, b.source_url, b.srid, b.is_active,
       CASE WHEN b.code = 'vn_admin_2025_34' THEN DATE '2025-07-01'
            ELSE b.effective_from END AS effective_from,
       CASE WHEN b.code = 'vn_admin_pre_2025_63' THEN DATE '2025-06-30'
            ELSE b.effective_to END AS effective_to
FROM gis.boundary_sets b;

ALTER TABLE rag.document_scopes
    ADD COLUMN applies_from date,
    ADD COLUMN applies_to date,
    ADD COLUMN applicability_source_url text,
    ADD CONSTRAINT document_scopes_applicability_dates
        CHECK (applies_from IS NULL OR applies_to IS NULL OR applies_from <= applies_to),
    ADD CONSTRAINT document_scopes_applicability_source
        CHECK (applicability_source_url IS NULL OR applicability_source_url ~ '^https?://[^[:space:]]+$');

COMMENT ON COLUMN rag.document_scopes.applicability_source_url IS
    'Verified legal source for later applicability to this precise geography. Never backfilled from a crosswalk.';
