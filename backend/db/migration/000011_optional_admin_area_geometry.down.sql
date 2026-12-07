-- Chỉ xóa các bản ghi metadata-only do importer của migration này hỗ trợ.
-- Xóa cấp 3 trước cấp 2 để không vi phạm self-referencing foreign key.
DELETE FROM gis.admin_areas
WHERE admin_level = 3
  AND geom IS NULL
  AND source_properties->>'directorySource' = 'provinces.open-api.vn/v1';

DELETE FROM gis.admin_areas
WHERE admin_level = 2
  AND geom IS NULL
  AND source_properties->>'directorySource' = 'provinces.open-api.vn/v1';

-- Không âm thầm xóa dữ liệu NULL geometry từ một nguồn khác. Nếu còn bản ghi
-- như vậy, rollback phải dừng để người vận hành xử lý có chủ đích.
DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM gis.admin_areas
        WHERE geom IS NULL
    ) THEN
        RAISE EXCEPTION
            'Cannot restore geom NOT NULL: gis.admin_areas still contains rows without geometry';
    END IF;
END
$$;

ALTER TABLE gis.admin_areas
DROP CONSTRAINT IF EXISTS admin_areas_geometry_status_consistency_check,
DROP CONSTRAINT IF EXISTS admin_areas_geometry_status_check;

ALTER TABLE gis.admin_areas
DROP COLUMN IF EXISTS geometry_status;

ALTER TABLE gis.admin_areas
ALTER COLUMN geom SET NOT NULL;
