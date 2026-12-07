-- Diện tích được promote khỏi source_properties để API không phụ thuộc vào
-- cấu trúc properties khác nhau giữa các bộ GeoJSON.
ALTER TABLE gis.admin_areas
ADD COLUMN area_km2 numeric(14, 2),
ADD COLUMN area_method text;

ALTER TABLE gis.admin_areas
ADD CONSTRAINT admin_areas_area_km2_positive_check
CHECK (
    area_km2 IS NULL
    OR area_km2 > 0
),
ADD CONSTRAINT admin_areas_area_method_check
CHECK (
    area_method IS NULL
    OR area_method IN (
        'source_metadata',
        'postgis_geography'
    )
),
ADD CONSTRAINT admin_areas_area_value_method_pair_check
CHECK (
    (
        area_km2 IS NULL
        AND area_method IS NULL
    )
    OR
    (
        area_km2 IS NOT NULL
        AND area_method IS NOT NULL
    )
);

COMMENT ON COLUMN gis.admin_areas.area_km2 IS
    'Administrative area in square kilometres. Populated from source metadata when available, otherwise calculated from the stored boundary.';

COMMENT ON COLUMN gis.admin_areas.area_method IS
    'Lineage of area_km2: source_metadata or postgis_geography.';
