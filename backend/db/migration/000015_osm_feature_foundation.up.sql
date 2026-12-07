CREATE SCHEMA IF NOT EXISTS osm_stage;

CREATE TABLE gis.osm_import_runs (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    source_id bigint NOT NULL REFERENCES catalog.sources(id) ON DELETE RESTRICT,
    boundary_set_id bigint NOT NULL REFERENCES gis.boundary_sets(id) ON DELETE RESTRICT,
    source_snapshot text NOT NULL,
    source_path text NOT NULL,
    source_sha256 text NOT NULL,
    status text NOT NULL DEFAULT 'running',
    staged_feature_count bigint,
    active_feature_count bigint,
    feature_area_link_count bigint,
    metadata jsonb NOT NULL DEFAULT '{}'::jsonb,
    error_message text,
    started_at timestamptz NOT NULL DEFAULT now(),
    completed_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT osm_import_runs_snapshot_unique
        UNIQUE (source_id, boundary_set_id, source_sha256),
    CONSTRAINT osm_import_runs_snapshot_not_blank
        CHECK (char_length(btrim(source_snapshot)) > 0),
    CONSTRAINT osm_import_runs_source_path_not_blank
        CHECK (char_length(btrim(source_path)) > 0),
    CONSTRAINT osm_import_runs_sha256_check
        CHECK (source_sha256 ~ '^[0-9a-f]{64}$'),
    CONSTRAINT osm_import_runs_status_check
        CHECK (status IN ('running', 'completed', 'failed')),
    CONSTRAINT osm_import_runs_metadata_object_check
        CHECK (jsonb_typeof(metadata) = 'object')
);

CREATE TABLE gis.osm_features (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    current_import_run_id bigint NOT NULL
        REFERENCES gis.osm_import_runs(id) ON DELETE RESTRICT,
    osm_type char(1) NOT NULL,
    osm_id bigint NOT NULL,
    feature_type text NOT NULL,
    subtype text,
    name text,
    tags jsonb NOT NULL DEFAULT '{}'::jsonb,
    geom geometry(Geometry, 4326) NOT NULL,
    source_snapshot text NOT NULL,
    is_active boolean NOT NULL DEFAULT true,
    first_seen_at timestamptz NOT NULL DEFAULT now(),
    last_seen_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT osm_features_identity_unique
        UNIQUE (osm_type, osm_id, feature_type),
    CONSTRAINT osm_features_osm_type_check
        CHECK (osm_type IN ('n', 'w', 'r')),
    CONSTRAINT osm_features_osm_id_check
        CHECK (osm_id > 0),
    CONSTRAINT osm_features_feature_type_check
        CHECK (feature_type IN (
            'major_road',
            'railway',
            'railway_station',
            'airport',
            'port',
            'industrial_area',
            'hospital',
            'university'
        )),
    CONSTRAINT osm_features_tags_object_check
        CHECK (jsonb_typeof(tags) = 'object'),
    CONSTRAINT osm_features_geometry_not_empty_check
        CHECK (NOT ST_IsEmpty(geom)),
    CONSTRAINT osm_features_geometry_valid_check
        CHECK (ST_IsValid(geom))
);

CREATE TABLE gis.osm_feature_admin_areas (
    feature_id bigint NOT NULL REFERENCES gis.osm_features(id) ON DELETE CASCADE,
    admin_area_id bigint NOT NULL,
    boundary_set_id bigint NOT NULL,
    intersection_length_km numeric,
    intersection_area_km2 numeric,
    created_at timestamptz NOT NULL DEFAULT now(),

    PRIMARY KEY (feature_id, admin_area_id),
    CONSTRAINT osm_feature_admin_areas_boundary_fk
        FOREIGN KEY (admin_area_id, boundary_set_id)
        REFERENCES gis.admin_areas(id, boundary_set_id)
        ON DELETE CASCADE,
    CONSTRAINT osm_feature_admin_areas_length_check
        CHECK (intersection_length_km IS NULL OR intersection_length_km >= 0),
    CONSTRAINT osm_feature_admin_areas_area_check
        CHECK (intersection_area_km2 IS NULL OR intersection_area_km2 >= 0)
);

CREATE INDEX osm_features_type_active_idx
    ON gis.osm_features (feature_type, subtype)
    WHERE is_active;

CREATE INDEX osm_features_geom_gist_idx
    ON gis.osm_features USING gist (geom);

CREATE INDEX osm_feature_admin_areas_area_idx
    ON gis.osm_feature_admin_areas (admin_area_id, feature_id);

COMMENT ON TABLE gis.osm_features IS
    'Selected current OpenStreetMap features used by map layers and accessibility analysis.';

COMMENT ON TABLE gis.osm_feature_admin_areas IS
    'Spatial membership and clipped length/area of selected OSM features by administrative area.';

COMMENT ON SCHEMA osm_stage IS
    'Replaceable osm2pgsql Flex staging tables; never queried by frontend APIs.';
