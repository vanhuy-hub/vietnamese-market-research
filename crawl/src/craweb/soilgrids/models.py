"""
Mục đích:
    Khai báo contract bất biến cho discovery, boundary và observation SoilGrids.

Luồng xử lý:
    Tên file được ánh xạ thành RasterFile; GeoJSON thành BoundaryFeature; kết quả
    ba tầng sâu được gộp thành SoilObservation trước khi ghi CSV.

Logic lõi:
    Danh mục thuộc tính giữ hệ số chuyển đổi của SoilGrids và đơn vị chuẩn để mọi
    bước xử lý sử dụng cùng một định nghĩa.

Thư viện:
    Standard library: dataclasses, pathlib, typing.

Input/Output:
    Input: metadata raster, GeoJSON feature và kết quả zonal mean.
    Output: các dataclass có kiểu rõ ràng.

Lưu ý:
    Sáu thuộc tính hiện tại đều có conversion_factor=10 theo tài liệu SoilGrids.
"""

from __future__ import annotations

from dataclasses import dataclass
from pathlib import Path
from typing import Any


@dataclass(frozen=True, slots=True)
class SoilProperty:
    code: str
    label: str
    unit: str
    conversion_factor: float


@dataclass(frozen=True, slots=True)
class SoilDepth:
    code: str
    thickness_cm: int


SOIL_PROPERTIES: tuple[SoilProperty, ...] = (
    SoilProperty("phh2o", "pH đất trong nước", "pH", 10.0),
    SoilProperty("cec", "Khả năng trao đổi cation", "cmol(c)/kg", 10.0),
    SoilProperty("clay", "Tỷ lệ sét", "%", 10.0),
    SoilProperty("sand", "Tỷ lệ cát", "%", 10.0),
    SoilProperty("silt", "Tỷ lệ limon", "%", 10.0),
    SoilProperty("soc", "Carbon hữu cơ trong đất", "g/kg", 10.0),
)

DEPTHS: tuple[SoilDepth, ...] = (
    SoilDepth("0-5cm", 5),
    SoilDepth("5-15cm", 10),
    SoilDepth("15-30cm", 15),
)


@dataclass(frozen=True, slots=True)
class RasterFile:
    property_code: str
    depth_code: str
    path: Path


@dataclass(frozen=True, slots=True)
class BoundaryFeature:
    code: str
    name: str
    geometry: dict[str, Any]
    admin_level: int = 1

    def as_geojson_feature(self) -> dict[str, Any]:
        return {
            "type": "Feature",
            "properties": {
                "geo_code": self.code,
                "geo_name": self.name,
                "admin_level": self.admin_level,
            },
            "geometry": self.geometry,
        }


@dataclass(frozen=True, slots=True)
class SoilObservation:
    source_batch: int
    source_row_index: int
    geo_code: str
    geo_name: str
    admin_level: int
    property_code: str
    property_label: str
    unit: str
    value: float | None
    status: str
    source_files: tuple[str, ...]
