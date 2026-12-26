BEGIN;
CREATE SCHEMA planning;

CREATE TABLE planning.layers (
    id smallint PRIMARY KEY,
    kind text NOT NULL UNIQUE
);

INSERT INTO planning.layers VALUES
    (0, 'detailed_planned_roads'),
    (1, 'general_planned_roads'),
    (2, 'subdivision_planned_roads'),
    (3, 'architecture'),
    (4, 'detailed_land_use'),
    (5, 'general_land_use'),
    (6, 'subdivision_land_use'),
    (7, 'detailed_project_boundary'),
    (8, 'subdivision_project_boundary');

CREATE TABLE planning.import_runs (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    layer_id smallint NOT NULL REFERENCES planning.layers(id),
    manifest_sha256 text NOT NULL,
    source_url text NOT NULL,
    captured_at timestamptz NOT NULL,
    expected_count bigint NOT NULL CHECK (expected_count >= 0),
    metadata jsonb NOT NULL,
    imported_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE(layer_id, manifest_sha256)
);

CREATE TABLE planning.features (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    run_id bigint NOT NULL REFERENCES planning.import_runs(id) ON DELETE CASCADE,
    object_id bigint NOT NULL,
    properties jsonb NOT NULL,
    raw_geometry jsonb,
    geom geometry(Geometry, 4326),
    geometry_status text NOT NULL
        CHECK (geometry_status IN ('valid','missing','invalid')),
    geometry_issue text,
    source_file text NOT NULL,
    UNIQUE(run_id, object_id),
    CHECK ((geometry_status = 'valid') = (geom IS NOT NULL))
);
CREATE INDEX planning_features_geom_idx
    ON planning.features USING gist(geom);

CREATE TABLE planning.feature_admin_areas (
    feature_id bigint NOT NULL REFERENCES planning.features(id) ON DELETE CASCADE,
    boundary_set_id bigint NOT NULL,
    admin_area_id bigint NOT NULL,
    PRIMARY KEY(feature_id, boundary_set_id, admin_area_id),
    FOREIGN KEY(admin_area_id, boundary_set_id)
        REFERENCES gis.admin_areas(id, boundary_set_id) ON DELETE RESTRICT
);
CREATE INDEX planning_feature_area_idx
    ON planning.feature_admin_areas(boundary_set_id, admin_area_id);

COMMIT;