"""
Mục đích:
    Cắt một raster SoilGrids về Việt Nam và tính mean cho từng địa giới.

Luồng xử lý:
    Đọc CRS raster, chuyển polygon EPSG:4326 sang CRS đó, mask/crop raster, ghi
    GeoTIFF Việt Nam và chạy exactextract cho các polygon đã chọn.

Logic lõi:
    SoilGrids 1000 m dùng lưới diện tích đồng đều; zonal mean được cân theo phần
    pixel giao polygon. Giá trị NoData/âm bị loại trước khi thống kê.

Thư viện:
    Third-party: numpy, rasterio, exactextract. Standard library: dataclasses,
    math, pathlib.

Input/Output:
    Input: GeoTIFF toàn cầu và BoundaryFeature EPSG:4326.
    Output: GeoTIFF đã cắt, metadata và map geo_code -> raw mean.

Lưu ý:
    Không quy đổi đơn vị trong module này; pipeline áp dụng conversion factor sau.
"""

from __future__ import annotations

import math
from dataclasses import dataclass
from pathlib import Path

from .models import BoundaryFeature


OUTPUT_NODATA = -9999.0


@dataclass(frozen=True, slots=True)
class RasterMetadata:
    width: int
    height: int
    crs: str
    resolution_x: float
    resolution_y: float


def extract_area_means(
    source_path: Path,
    output_path: Path,
    boundaries: list[BoundaryFeature],
) -> tuple[dict[str, float | None], RasterMetadata]:
    try:
        import numpy as np
        import rasterio
        from exactextract import exact_extract
        from rasterio.mask import mask
        from rasterio.warp import transform_geom
    except ImportError as exc:  # pragma: no cover - phụ thuộc môi trường GIS
        raise RuntimeError("install numpy, rasterio and exactextract first") from exc

    output_path.parent.mkdir(parents=True, exist_ok=True)
    with rasterio.open(source_path) as source:
        if source.count != 1 or source.crs is None:
            raise ValueError(f"{source_path.name} must have one band and a CRS")
        projected_features = []
        for feature in boundaries:
            geometry = transform_geom("EPSG:4326", source.crs, feature.geometry)
            projected_features.append(
                {
                    "type": "Feature",
                    "properties": {"geo_code": feature.code, "geo_name": feature.name},
                    "geometry": geometry,
                }
            )
        clipped, transform = mask(
            source,
            [item["geometry"] for item in projected_features],
            crop=True,
            filled=False,
            indexes=1,
        )
        data = clipped.astype("float32").filled(OUTPUT_NODATA)
        invalid = (~np.isfinite(data)) | (data < 0)
        data[invalid] = OUTPUT_NODATA
        if int(np.count_nonzero(~invalid)) == 0:
            raise ValueError(f"{source_path.name} has no valid cells over Vietnam")
        profile = source.profile.copy()
        profile.update(
            driver="GTiff", width=data.shape[1], height=data.shape[0], count=1,
            dtype="float32", transform=transform, nodata=OUTPUT_NODATA,
            compress="DEFLATE", predictor=3, tiled=True, BIGTIFF="IF_SAFER",
        )
        temporary = output_path.with_suffix(output_path.suffix + ".tmp")
        with rasterio.open(temporary, "w", **profile) as target:
            target.write(data, 1)
        temporary.replace(output_path)

    results = exact_extract(
        str(output_path),
        projected_features,
        ["raw_mean=mean", "valid_pixel_equivalent=count"],
        include_cols=["geo_code", "geo_name"],
        strategy="feature-sequential",
        output="geojson",
    )
    means: dict[str, float | None] = {}
    for result in results:
        properties = result.get("properties", {})
        code = str(properties.get("geo_code", "")).strip()
        if not code or code in means:
            raise ValueError(f"invalid zonal result for area {code!r}")
        raw_value = properties.get("raw_mean")
        if _is_missing_zonal_value(raw_value):
            means[code] = None
            continue
        value = _finite(raw_value, f"mean for {code}")
        count = _finite(properties.get("valid_pixel_equivalent"), f"count for {code}")
        if value < 0 or count <= 0:
            raise ValueError(f"invalid zonal result for area {code!r}")
        means[code] = value
    if len(means) != len(boundaries):
        raise ValueError(f"zonal result has {len(means)} areas; expected {len(boundaries)}")

    with rasterio.open(output_path) as output:
        metadata = RasterMetadata(
            output.width, output.height, str(output.crs),
            float(output.res[0]), float(output.res[1]),
        )
    return means, metadata


# Backward-compatible alias for existing callers of the province-only pipeline.
extract_province_means = extract_area_means


def _finite(value: object, label: str) -> float:
    if value is None:
        raise ValueError(f"{label} is missing")
    number = float(value)
    if not math.isfinite(number):
        raise ValueError(f"{label} is not finite")
    return number


def _is_missing_zonal_value(value: object) -> bool:
    """Treat exactextract's None/NaN result as missing soil coverage."""

    if value is None:
        return True
    try:
        return math.isnan(float(value))
    except (TypeError, ValueError):
        return False
