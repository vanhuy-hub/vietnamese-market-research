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
        'university',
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
    ));

COMMENT ON TABLE gis.osm_features IS
    'Selected OpenStreetMap infrastructure, amenities, natural resources and extraction sites used by map layers and area summaries.';
