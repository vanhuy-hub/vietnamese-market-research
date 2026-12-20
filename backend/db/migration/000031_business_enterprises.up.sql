BEGIN;

CREATE SCHEMA business;

CREATE TABLE business.enterprises (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tax_code text,
    name text NOT NULL CHECK (btrim(name) <> ''),
    short_name text,
    industry_code text,
    industry_name text,
    industry_group text,
    status text,
    established_date date,
    registered_address text,
    office_address text NOT NULL,
    source text NOT NULL,
    source_key text NOT NULL CHECK (btrim(source_key) <> ''),
    source_updated_at timestamptz,
    source_file text NOT NULL,
    source_sha256 text NOT NULL CHECK (source_sha256 ~ '^[a-f0-9]{64}$'),
    import_snapshot_at timestamptz NOT NULL,
    raw_data jsonb NOT NULL CHECK (jsonb_typeof(raw_data) = 'object'),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (source, source_key)
);

CREATE INDEX enterprises_tax_code_idx ON business.enterprises (tax_code)
    WHERE tax_code IS NOT NULL;
CREATE INDEX enterprises_industry_code_idx ON business.enterprises (industry_code);
CREATE INDEX enterprises_name_lower_idx ON business.enterprises (lower(name));

CREATE TABLE business.enterprise_locations (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    enterprise_id bigint NOT NULL REFERENCES business.enterprises(id) ON DELETE RESTRICT,
    location_key text NOT NULL,
    location_type text NOT NULL CHECK (location_type IN ('office', 'headquarters', 'branch', 'production_site', 'other')),
    address text NOT NULL,
    geom geometry(Point, 4326) NOT NULL,
    boundary_set_id bigint NOT NULL,
    admin_area_id bigint NOT NULL,
    location_source text NOT NULL,
    location_accuracy text NOT NULL CHECK (location_accuracy IN (
        'company_match_candidate', 'address_match_candidate', 'street_approximate',
        'industrial_park_approximate', 'verified_exact'
    )),
    verification_status text NOT NULL DEFAULT 'unverified'
        CHECK (verification_status IN ('unverified', 'verified', 'needs_recheck')),
    location_evidence jsonb NOT NULL CHECK (jsonb_typeof(location_evidence) = 'object'),
    geocoded_at timestamptz NOT NULL,
    import_snapshot_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (enterprise_id, location_key),
    FOREIGN KEY (admin_area_id, boundary_set_id)
        REFERENCES gis.admin_areas(id, boundary_set_id) ON DELETE RESTRICT,
    CHECK (NOT ST_IsEmpty(geom) AND ST_X(geom) BETWEEN -180 AND 180 AND ST_Y(geom) BETWEEN -90 AND 90),
    CHECK (location_accuracy <> 'verified_exact' OR verification_status = 'verified')
);

CREATE INDEX enterprise_locations_geom_idx ON business.enterprise_locations USING gist (geom);
CREATE INDEX enterprise_locations_area_idx ON business.enterprise_locations (boundary_set_id, admin_area_id);
CREATE INDEX enterprise_locations_verification_idx ON business.enterprise_locations (verification_status);

COMMENT ON COLUMN business.enterprises.tax_code IS 'Reported identifier as text; not independently verified.';
COMMENT ON COLUMN business.enterprises.office_address IS 'Office address from source, not proof of the registered legal address.';
COMMENT ON COLUMN business.enterprises.established_date IS 'Unknown unless source explicitly supplies establishment date; production start year is distinct.';
COMMENT ON COLUMN business.enterprise_locations.geom IS 'Geocoded office candidate; consult location_accuracy and verification_status.';
COMMENT ON COLUMN business.enterprise_locations.admin_area_id IS 'Ward covering the candidate point, not proof of enterprise administrative registration.';

COMMIT;
