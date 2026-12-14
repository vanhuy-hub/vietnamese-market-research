-- Data vintage and administrative-boundary vintage are independent axes.
-- These tables are initially empty: a migration cannot reconstruct earlier
-- states of mutable gis.osm_features.
CREATE TABLE gis.osm_snapshots (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    source_id bigint NOT NULL REFERENCES catalog.sources(id) ON DELETE RESTRICT,
    source_snapshot text NOT NULL CHECK (btrim(source_snapshot) <> ''),
    source_sha256 text NOT NULL CHECK (source_sha256 ~ '^[0-9a-f]{64}$'),
    processor_version text NOT NULL CHECK (btrim(processor_version) <> ''),
    observed_on date NOT NULL,
    feature_count bigint NOT NULL DEFAULT 0 CHECK (feature_count >= 0),
    recorded_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (source_id, source_sha256, processor_version)
);
CREATE INDEX osm_snapshots_by_observation ON gis.osm_snapshots(observed_on DESC, id DESC);

CREATE TABLE gis.osm_snapshot_features (
    snapshot_id bigint NOT NULL REFERENCES gis.osm_snapshots(id) ON DELETE RESTRICT,
    osm_type char(1) NOT NULL CHECK (osm_type IN ('n','w','r')),
    osm_id bigint NOT NULL CHECK (osm_id > 0),
    feature_type text NOT NULL CHECK (btrim(feature_type) <> ''),
    subtype text,
    name text,
    tags jsonb NOT NULL CHECK (jsonb_typeof(tags) = 'object'),
    geom geometry(Geometry,4326) NOT NULL CHECK (NOT ST_IsEmpty(geom) AND ST_IsValid(geom)),
    PRIMARY KEY (snapshot_id, osm_type, osm_id, feature_type)
);
CREATE INDEX osm_snapshot_features_geom_idx ON gis.osm_snapshot_features USING gist(geom);
CREATE INDEX osm_snapshot_features_types_idx ON gis.osm_snapshot_features(snapshot_id, feature_type, subtype);

-- The live link table has only one projection per administrative boundary set.
-- Track what was actually built; do not fabricate manifests for existing data.
CREATE TABLE gis.osm_current_boundary_links (
    boundary_set_id bigint PRIMARY KEY REFERENCES gis.boundary_sets(id) ON DELETE CASCADE,
    import_run_id bigint NOT NULL REFERENCES gis.osm_import_runs(id) ON DELETE RESTRICT,
    linked_admin_levels smallint[] NOT NULL
      CHECK (cardinality(linked_admin_levels) > 0 AND linked_admin_levels <@ ARRAY[1,3]::smallint[]),
    province_link_count bigint NOT NULL CHECK (province_link_count >= 0),
    ward_link_count bigint NOT NULL CHECK (ward_link_count >= 0),
    rebuilt_at timestamptz NOT NULL DEFAULT now()
);
COMMENT ON TABLE gis.osm_snapshots IS 'Dated archive captured from verified, staged OSM extracts; observed_on is the source date, not ingestion time.';
COMMENT ON TABLE gis.osm_snapshot_features IS 'Append-only point-in-time feature payload. Live feature updates never overwrite archive rows.';
COMMENT ON TABLE gis.osm_current_boundary_links IS 'Separates current feature imports from reusable intersection projections onto one or more boundary versions.';
