"""
Mục đích:
    Khai báo các kiểu dữ liệu bất biến dùng giữa các bước của pipeline CHIRPS.

Luồng xử lý:
    Raster đầu vào và polygon địa giới được chuẩn hóa thành dataclass. Kết quả zonal
    statistics được biểu diễn bằng AnnualObservation trước khi ghi Silver CSV.

Logic lõi:
    BoundaryFeature giữ cả ID PostGIS và geometry GeoJSON để artifact Silver có
    thể được kiểm tra ngược với đúng phiên bản địa giới đã dùng.

Thư viện:
    Chỉ dùng Python standard library: dataclasses, pathlib và typing.

Input/Output:
    Input: đường dẫn raster, bản ghi ranh giới và kết quả thống kê.
    Output: các object có kiểu rõ ràng cho discovery, raster và Silver writer.

Lưu ý:
    Không chứa thao tác I/O hoặc phụ thuộc GIS; vì vậy module có thể unit test mà
    không cần cài rasterio hay exactextract.
"""

from __future__ import annotations

from dataclasses import dataclass
from pathlib import Path
from typing import Any


@dataclass(frozen=True, slots=True)
class RasterFile:
    """Một raster CHIRPS annual đã được nhận diện từ tên file."""

    year: int
    path: Path


@dataclass(frozen=True, slots=True)
class BoundaryFeature:
    """Một địa giới thuộc đúng boundary set được lấy từ PostGIS."""

    admin_area_id: int
    boundary_set_id: int
    admin_level: int
    code: str
    name: str
    area_m2: float
    geometry: dict[str, Any]

    def as_geojson_feature(self) -> dict[str, Any]:
        return {
            "type": "Feature",
            "properties": {
                "admin_area_id": self.admin_area_id,
                "boundary_set_id": self.boundary_set_id,
                "admin_level": self.admin_level,
                "geo_code": self.code,
                "geo_name": self.name,
                "area_m2": self.area_m2,
            },
            "geometry": self.geometry,
        }


@dataclass(frozen=True, slots=True)
class AnnualObservation:
    """Giá trị lượng mưa năm đã tổng hợp theo một địa giới."""

    source_batch: int
    source_row_index: int
    admin_area_id: int
    admin_level: int
    geo_code: str
    geo_name: str
    year: int
    value_mm: float | None
    status: str
    valid_area_m2: float
    coverage_ratio: float
    valid_pixel_equivalent: float
    source_file: str
    spatial_resolution: str
