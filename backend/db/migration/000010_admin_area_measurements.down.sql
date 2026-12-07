ALTER TABLE gis.admin_areas
DROP CONSTRAINT IF EXISTS admin_areas_area_value_method_pair_check,
DROP CONSTRAINT IF EXISTS admin_areas_area_method_check,
DROP CONSTRAINT IF EXISTS admin_areas_area_km2_positive_check;

ALTER TABLE gis.admin_areas
DROP COLUMN IF EXISTS area_method,
DROP COLUMN IF EXISTS area_km2;
