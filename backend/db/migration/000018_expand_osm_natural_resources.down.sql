DELETE FROM gis.osm_features
WHERE feature_type IN (
    'education',
    'waterway',
    'water_body',
    'wetland',
    'spring_waterfall',
    'cave',
    'peak',
    'beach',
    'protected_area',
    'mineral_site'
);

ALTER TABLE gis.osm_features
    DROP CONSTRAINT osm_features_feature_type_check;

ALTER TABLE gis.osm_features
    ADD CONSTRAINT osm_features_feature_type_check
    CHECK (feature_type IN (
        'major_road',
        'railway',
        'railway_station',
        'airport',
        'port',
        'industrial_area',
        'hospital',
        'university'
    ));

COMMENT ON TABLE gis.osm_features IS
    'Selected current OpenStreetMap features used by map layers and accessibility analysis.';
