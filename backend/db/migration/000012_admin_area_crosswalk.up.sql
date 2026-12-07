-- A crosswalk set describes one reviewed conversion between two complete
-- administrative-boundary versions. The legal basis is stored once at set
-- level so every row can be audited without duplicating document metadata.
CREATE TABLE gis.admin_area_crosswalk_sets (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,

    code text NOT NULL UNIQUE,
    name text NOT NULL,

    source_boundary_set_id bigint NOT NULL
        REFERENCES gis.boundary_sets(id)
        ON DELETE RESTRICT,

    target_boundary_set_id bigint NOT NULL
        REFERENCES gis.boundary_sets(id)
        ON DELETE RESTRICT,

    effective_from date NOT NULL,
    legal_basis jsonb NOT NULL,
    config_version integer NOT NULL,
    metadata jsonb NOT NULL DEFAULT '{}'::jsonb,

    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT admin_area_crosswalk_sets_identity_unique
        UNIQUE (
            id,
            source_boundary_set_id,
            target_boundary_set_id
        ),

    CONSTRAINT admin_area_crosswalk_sets_scope_unique
        UNIQUE (
            source_boundary_set_id,
            target_boundary_set_id,
            effective_from
        ),

    CONSTRAINT admin_area_crosswalk_sets_code_not_blank_check
        CHECK (char_length(btrim(code)) > 0),

    CONSTRAINT admin_area_crosswalk_sets_name_not_blank_check
        CHECK (char_length(btrim(name)) > 0),

    CONSTRAINT admin_area_crosswalk_sets_distinct_boundaries_check
        CHECK (source_boundary_set_id <> target_boundary_set_id),

    CONSTRAINT admin_area_crosswalk_sets_legal_basis_check
        CHECK (
            jsonb_typeof(legal_basis) = 'array'
            AND jsonb_array_length(legal_basis) > 0
        ),

    CONSTRAINT admin_area_crosswalk_sets_config_version_check
        CHECK (config_version > 0),

    CONSTRAINT admin_area_crosswalk_sets_metadata_check
        CHECK (jsonb_typeof(metadata) = 'object')
);


-- Every entry maps one whole source province into exactly one target
-- province. allocation_weight is explicit provenance for downstream
-- aggregation and must be 1 for this whole-province crosswalk.
CREATE TABLE gis.admin_area_crosswalk_entries (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,

    crosswalk_set_id bigint NOT NULL,
    source_boundary_set_id bigint NOT NULL,
    target_boundary_set_id bigint NOT NULL,

    source_admin_area_id bigint NOT NULL,
    target_admin_area_id bigint NOT NULL,

    relation_type text NOT NULL,
    allocation_weight numeric(12, 9) NOT NULL DEFAULT 1,
    notes text,

    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT admin_area_crosswalk_entries_set_scope_fk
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
        ON DELETE CASCADE,

    CONSTRAINT admin_area_crosswalk_entries_source_area_fk
        FOREIGN KEY (
            source_admin_area_id,
            source_boundary_set_id
        )
        REFERENCES gis.admin_areas (id, boundary_set_id)
        ON DELETE RESTRICT,

    CONSTRAINT admin_area_crosswalk_entries_target_area_fk
        FOREIGN KEY (
            target_admin_area_id,
            target_boundary_set_id
        )
        REFERENCES gis.admin_areas (id, boundary_set_id)
        ON DELETE RESTRICT,

    CONSTRAINT admin_area_crosswalk_entries_source_unique
        UNIQUE (crosswalk_set_id, source_admin_area_id),

    CONSTRAINT admin_area_crosswalk_entries_relation_type_check
        CHECK (relation_type IN ('unchanged', 'whole_merge')),

    CONSTRAINT admin_area_crosswalk_entries_weight_check
        CHECK (allocation_weight = 1),

    CONSTRAINT admin_area_crosswalk_entries_notes_not_blank_check
        CHECK (
            notes IS NULL
            OR char_length(btrim(notes)) > 0
        )
);

CREATE INDEX admin_area_crosswalk_entries_target_idx
    ON gis.admin_area_crosswalk_entries (
        crosswalk_set_id,
        target_admin_area_id,
        source_admin_area_id
    );

CREATE INDEX admin_area_crosswalk_entries_source_boundary_idx
    ON gis.admin_area_crosswalk_entries (
        source_boundary_set_id,
        source_admin_area_id
    );

CREATE INDEX admin_area_crosswalk_entries_target_boundary_idx
    ON gis.admin_area_crosswalk_entries (
        target_boundary_set_id,
        target_admin_area_id
    );

COMMENT ON TABLE gis.admin_area_crosswalk_sets IS
    'Reviewed, versioned conversions between two administrative boundary sets.';

COMMENT ON COLUMN gis.admin_area_crosswalk_sets.legal_basis IS
    'JSON array of official documents supporting the crosswalk.';

COMMENT ON TABLE gis.admin_area_crosswalk_entries IS
    'Province-level source-to-target memberships belonging to a reviewed crosswalk set.';

COMMENT ON COLUMN gis.admin_area_crosswalk_entries.allocation_weight IS
    'Fraction of the source administrative area assigned to the target; fixed at 1 because this crosswalk only supports whole provinces.';
