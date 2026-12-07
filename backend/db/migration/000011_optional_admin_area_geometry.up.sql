-- Cho phép lưu danh mục hành chính trước khi có đầy đủ polygon.
--
-- Các tỉnh của boundary set cũ đã có MultiPolygon. Nguồn
-- provinces.open-api.vn/v1 chỉ cung cấp cây tỉnh -> huyện -> xã, vì vậy các
-- bản ghi cấp 2 và 3 được lưu với geom = NULL và geometry_status = 'missing'.
-- Constraint nhất quán ngăn trạng thái nói có hình học nhưng geom lại rỗng
-- (hoặc ngược lại).
ALTER TABLE gis.admin_areas
ALTER COLUMN geom DROP NOT NULL;

ALTER TABLE gis.admin_areas
ADD COLUMN geometry_status text NOT NULL DEFAULT 'available';

ALTER TABLE gis.admin_areas
ADD CONSTRAINT admin_areas_geometry_status_check
CHECK (geometry_status IN ('available', 'missing')),
ADD CONSTRAINT admin_areas_geometry_status_consistency_check
CHECK (
    (
        geometry_status = 'available'
        AND geom IS NOT NULL
    )
    OR
    (
        geometry_status = 'missing'
        AND geom IS NULL
    )
);

COMMENT ON COLUMN gis.admin_areas.geometry_status IS
    'available when geom contains a real boundary; missing when only administrative metadata is available.';
