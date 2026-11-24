-- Bảo đảm website chỉ sử dụng một phiên bản địa giới active.
CREATE UNIQUE INDEX boundary_sets_one_active_idx
    ON gis.boundary_sets ((is_active))
    WHERE is_active = true;