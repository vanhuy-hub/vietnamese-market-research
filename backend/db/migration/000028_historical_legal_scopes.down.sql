ALTER TABLE rag.document_scopes
    DROP CONSTRAINT document_scopes_applicability_source,
    DROP CONSTRAINT document_scopes_applicability_dates,
    DROP COLUMN applicability_source_url,
    DROP COLUMN applies_to,
    DROP COLUMN applies_from;
DROP VIEW gis.boundary_periods;
