CREATE TABLE gis.boundary_sets (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,

    code text NOT NULL UNIQUE,
    name text NOT NULL,

    source_name text NOT NULL,
    source_url text,
    license text,

    effective_from date,
    effective_to date,

    srid integer NOT NULL DEFAULT 4326,
    is_active boolean NOT NULL DEFAULT false,

    metadata jsonb NOT NULL DEFAULT '{}'::jsonb,

    created_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT boundary_sets_code_not_blank_check
        CHECK (char_length(btrim(code)) > 0),

    CONSTRAINT boundary_sets_name_not_blank_check
        CHECK (char_length(btrim(name)) > 0),

    CONSTRAINT boundary_sets_source_name_not_blank_check
        CHECK (char_length(btrim(source_name)) > 0),

    CONSTRAINT boundary_sets_srid_check
        CHECK (srid = 4326),

    CONSTRAINT boundary_sets_effective_period_check
        CHECK (
            effective_to IS NULL
            OR effective_from IS NULL
            OR effective_to >= effective_from
        )
);

CREATE TABLE gis.admin_areas (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,

    boundary_set_id bigint NOT NULL
        REFERENCES gis.boundary_sets(id)
        ON DELETE CASCADE,

    parent_id bigint,

    code text NOT NULL,
    name text NOT NULL,

    -- 0: quốc gia
    -- 1: tỉnh/thành phố trực thuộc trung ương
    -- 2: quận/huyện/thành phố thuộc tỉnh
    -- 3: xã/phường/thị trấn
    admin_level smallint NOT NULL,

    -- Ví dụ: province, municipality, district, commune, ward
    admin_type text NOT NULL,

    geom geometry(MultiPolygon, 4326) NOT NULL,

    -- Giữ lại properties gốc chưa ánh xạ từ GeoJSON.
    source_properties jsonb NOT NULL DEFAULT '{}'::jsonb,

    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT admin_areas_id_boundary_set_unique
        UNIQUE (id, boundary_set_id),

    CONSTRAINT admin_areas_boundary_code_unique
        UNIQUE (boundary_set_id, admin_level, code),

    CONSTRAINT admin_areas_parent_same_boundary_set_fk
        FOREIGN KEY (parent_id, boundary_set_id)
        REFERENCES gis.admin_areas(id, boundary_set_id)
        ON DELETE RESTRICT,

    CONSTRAINT admin_areas_code_not_blank_check
        CHECK (char_length(btrim(code)) > 0),

    CONSTRAINT admin_areas_name_not_blank_check
        CHECK (char_length(btrim(name)) > 0),

    CONSTRAINT admin_areas_type_not_blank_check
        CHECK (char_length(btrim(admin_type)) > 0),

    CONSTRAINT admin_areas_level_check
        CHECK (admin_level BETWEEN 0 AND 3),

    CONSTRAINT admin_areas_parent_not_self_check
        CHECK (parent_id IS NULL OR parent_id <> id),

    CONSTRAINT admin_areas_geometry_not_empty_check
        CHECK (NOT ST_IsEmpty(geom)),

    CONSTRAINT admin_areas_geometry_valid_check
        CHECK (ST_IsValid(geom))
);

CREATE INDEX admin_areas_boundary_level_idx
    ON gis.admin_areas (boundary_set_id, admin_level);

CREATE INDEX admin_areas_parent_idx
    ON gis.admin_areas (parent_id)
    WHERE parent_id IS NOT NULL;

CREATE INDEX admin_areas_name_lower_idx
    ON gis.admin_areas (lower(name));

CREATE INDEX admin_areas_geom_gist_idx
    ON gis.admin_areas
    USING gist (geom);

COMMENT ON TABLE gis.boundary_sets IS
    'Versions of Vietnamese administrative boundaries.';

COMMENT ON TABLE gis.admin_areas IS
    'Administrative areas and their MultiPolygon boundaries.';

COMMENT ON COLUMN gis.admin_areas.geom IS
    'Administrative boundary stored as WGS84 MultiPolygon, SRID 4326.';

COMMENT ON COLUMN gis.admin_areas.source_properties IS
    'Original GeoJSON properties not yet mapped to relational columns.';

