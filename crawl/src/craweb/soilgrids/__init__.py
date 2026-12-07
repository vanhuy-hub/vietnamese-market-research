"""
Mục đích:
    Cung cấp namespace cho pipeline SoilGrids tầng đất mặt 0–30 cm.

Luồng xử lý:
    Các module con phát hiện 18 raster, đọc GeoJSON 34 tỉnh, tính zonal mean,
    quy đổi đơn vị và sinh Silver artifact.

Logic lõi:
    API package chỉ xuất các constant/type ổn định, không thực hiện I/O khi import.

Thư viện:
    Project module `models`; không cần dependency GIS tại thời điểm import.

Input/Output:
    Input: không có I/O trực tiếp.
    Output: danh mục thuộc tính và độ sâu SoilGrids được hỗ trợ.

Lưu ý:
    Chạy pipeline bằng `scripts/process_soilgrids_topsoil.py`.
"""

from .models import DEPTHS, SOIL_PROPERTIES, BoundaryFeature, SoilObservation

__all__ = ["DEPTHS", "SOIL_PROPERTIES", "BoundaryFeature", "SoilObservation"]
