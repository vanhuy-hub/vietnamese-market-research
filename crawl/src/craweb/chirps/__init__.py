"""
Mục đích:
    Cung cấp namespace công khai cho pipeline lượng mưa năm CHIRPS.

Luồng xử lý:
    Các module con phát hiện raster, lấy ranh giới, chạy zonal statistics và tạo
    Silver artifact; file này chỉ xuất các kiểu dữ liệu dùng chung.

Logic lõi:
    Giữ API package nhỏ để caller không phụ thuộc vào chi tiết I/O hoặc GIS.

Thư viện:
    Project module `models`; không có dependency bên thứ ba tại thời điểm import.

Input/Output:
    Input: không có I/O trực tiếp.
    Output: RasterFile, BoundaryFeature và AnnualObservation.

Lưu ý:
    Chạy pipeline qua `scripts/process_chirps_annual.py`, không qua module này.
"""

from .models import AnnualObservation, BoundaryFeature, RasterFile

__all__ = ["AnnualObservation", "BoundaryFeature", "RasterFile"]
