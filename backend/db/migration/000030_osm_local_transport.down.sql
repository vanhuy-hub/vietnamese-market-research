BEGIN;

DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM gis.osm_features
        WHERE feature_type IN ('local_road', 'alley', 'service_road', 'path')
    ) THEN
        RAISE EXCEPTION
            'Cannot roll back migration 000030: local transport features still exist in gis.osm_features';
    END IF;
END;
$$;

ALTER TABLE gis.osm_features
    DROP CONSTRAINT osm_features_feature_type_check,
    ADD CONSTRAINT osm_features_feature_type_check CHECK (
        feature_type IN (
            'major_road', 'railway', 'railway_station',
            'airport', 'port', 'industrial_area', 'hospital',
            'university', 'education', 'waterway', 'water_body',
            'wetland', 'spring_waterfall', 'cave', 'peak', 'beach',
            'protected_area', 'mineral_site'
        )
    );

COMMIT;