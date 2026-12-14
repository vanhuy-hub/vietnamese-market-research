-- Destructive to archived snapshots and recorded link provenance. Back up first.
DROP TABLE gis.osm_current_boundary_links;
DROP TABLE gis.osm_snapshot_features;
DROP TABLE gis.osm_snapshots;
