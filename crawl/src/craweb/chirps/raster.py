"""
Mục đích:
    Cắt raster CHIRPS và tính lượng mưa năm trung bình theo địa giới được chọn.

Luồng xử lý:
    1. Kiểm tra raster có một band, EPSG:4326 và độ phân giải hợp lệ.
    2. Chỉ đọc window giao với các polygon Việt Nam và mask phần bên ngoài.
    3. Chuẩn hóa mọi giá trị âm thành NoData vì lượng mưa không thể âm.
    4. Dùng exactextract tính mean/count với diện tích cầu theo mét vuông.

Logic lõi:
    `mean(coverage_weight=area_spherical_m2)` cân theo diện tích thực của phần
    pixel giao polygon, tránh sai lệch do pixel ở các vĩ độ khác nhau hoặc chỉ
    giao một phần biên địa giới.

Thư viện:
    - math, pathlib: standard library.
    - numpy, rasterio, exactextract: xử lý raster/zonal statistics.

Input/Output:
    Input: annual GeoTIFF, danh sách BoundaryFeature và năm/batch.
    Output: GeoTIFF đã cắt cùng danh sách AnnualObservation.

Lưu ý:
    CHIRPS là sản phẩm trên đất liền. coverage_ratio thấp ở xã đảo hoặc polygon
    chứa mặt biển phải được kiểm tra, không được tự động điền 0.
"""

from __future__ import annotations

import math
from dataclasses import dataclass
from pathlib import Path

from .models import AnnualObservation, BoundaryFeature


OUTPUT_NODATA = -9999.0


@dataclass(frozen=True, slots=True)
class RasterMetadata:
    width: int
    height: int
    resolution_x: float
    resolution_y: float
    crs: str
    bounds: tuple[float, float, float, float]

    @property
    def resolution_label(self) -> str:
        return f"{abs(self.resolution_x):.8f}_degree"


def clip_and_sanitize_raster(
    source_path: Path,
    output_path: Path,
    boundaries: list[BoundaryFeature],
) -> RasterMetadata:
    try:
        import numpy as np
        import rasterio
        from rasterio.mask import mask
    except ImportError as exc:  # pragma: no cover - phụ thuộc môi trường GIS
        raise RuntimeError(
            "numpy and rasterio are required; install crawl dependencies first"
        ) from exc

    geometries = [feature.geometry for feature in boundaries]
    output_path.parent.mkdir(parents=True, exist_ok=True)

    with rasterio.open(source_path) as source:
        if source.count != 1:
            raise ValueError(f"{source_path.name} must contain exactly one band")
        if source.crs is None or source.crs.to_epsg() != 4326:
            raise ValueError(
                f"{source_path.name} must use EPSG:4326, got {source.crs}"
            )
        if source.width <= 0 or source.height <= 0:
            raise ValueError(f"{source_path.name} has invalid raster dimensions")

        clipped, transform = mask(
            source,
            geometries,
            crop=True,
            filled=True,
            nodata=OUTPUT_NODATA,
            indexes=1,
        )

        data = clipped.astype("float32", copy=False)
        invalid = (~np.isfinite(data)) | (data < 0)
        data[invalid] = OUTPUT_NODATA
        valid_count = int(np.count_nonzero(~invalid))
        if valid_count == 0:
            raise ValueError(f"{source_path.name} has no valid cells over Vietnam")

        profile = source.profile.copy()
        profile.update(
            driver="GTiff",
            width=data.shape[1],
            height=data.shape[0],
            count=1,
            dtype="float32",
            crs=source.crs,
            transform=transform,
            nodata=OUTPUT_NODATA,
            compress="DEFLATE",
            predictor=3,
            tiled=True,
            blockxsize=256,
            blockysize=256,
            BIGTIFF="IF_SAFER",
        )

        temporary = output_path.with_suffix(output_path.suffix + ".tmp")
        with rasterio.open(temporary, "w", **profile) as target:
            target.write(data, 1)
        temporary.replace(output_path)

    with rasterio.open(output_path) as clipped_source:
        bounds = clipped_source.bounds
        return RasterMetadata(
            width=clipped_source.width,
            height=clipped_source.height,
            resolution_x=float(clipped_source.res[0]),
            resolution_y=float(clipped_source.res[1]),
            crs=str(clipped_source.crs),
            bounds=(bounds.left, bounds.bottom, bounds.right, bounds.top),
        )


def extract_annual_observations(
    raster_path: Path,
    boundaries: list[BoundaryFeature],
    year: int,
    source_batch: int,
    source_file: str,
    metadata: RasterMetadata,
) -> list[AnnualObservation]:
    try:
        from exactextract import exact_extract
    except ImportError as exc:  # pragma: no cover - phụ thuộc môi trường GIS
        raise RuntimeError(
            "exactextract is required; install crawl dependencies first"
        ) from exc

    feature_collection = [feature.as_geojson_feature() for feature in boundaries]
    results = exact_extract(
        str(raster_path),
        feature_collection,
        [
            "annual_precipitation_mm=mean(coverage_weight=area_spherical_m2)",
            "valid_area_m2=count(coverage_weight=area_spherical_m2)",
            "valid_pixel_equivalent=count",
        ],
        include_cols=[
            "admin_area_id",
            "geo_code",
            "geo_name",
            "area_m2",
        ],
        strategy="feature-sequential",
        output="geojson",
    )

    by_id = {feature.admin_area_id: feature for feature in boundaries}
    observations: list[AnnualObservation] = []

    for result in results:
        properties = result.get("properties", {})
        admin_area_id = int(properties["admin_area_id"])
        boundary = by_id.get(admin_area_id)
        if boundary is None:
            raise ValueError(
                f"exactextract returned unknown admin_area_id {admin_area_id}"
            )

        raw_value = properties.get("annual_precipitation_mm")
        if _is_missing_zonal_value(raw_value):
            observations.append(
                AnnualObservation(
                    source_batch=source_batch,
                    source_row_index=0,
                    admin_area_id=admin_area_id,
                    admin_level=boundary.admin_level,
                    geo_code=boundary.code,
                    geo_name=boundary.name,
                    year=year,
                    value_mm=None,
                    status="no_coverage",
                    valid_area_m2=0.0,
                    coverage_ratio=0.0,
                    valid_pixel_equivalent=0.0,
                    source_file=source_file,
                    spatial_resolution=metadata.resolution_label,
                )
            )
            continue

        value = _required_finite_number(
            raw_value,
            f"annual precipitation for {boundary.code}",
        )
        valid_area_m2 = _required_finite_number(
            properties.get("valid_area_m2"),
            f"valid area for {boundary.code}",
        )
        pixel_equivalent = _required_finite_number(
            properties.get("valid_pixel_equivalent"),
            f"valid pixel count for {boundary.code}",
        )

        if value < 0:
            raise ValueError(
                f"area {boundary.code} has negative precipitation: {value}"
            )
        if valid_area_m2 <= 0 or pixel_equivalent <= 0:
            raise ValueError(f"area {boundary.code} has no valid raster coverage")

        coverage_ratio = valid_area_m2 / boundary.area_m2
        if coverage_ratio <= 0 or coverage_ratio > 1.02:
            raise ValueError(
                f"area {boundary.code} has invalid coverage ratio: "
                f"{coverage_ratio:.6f}"
            )
        coverage_ratio = min(coverage_ratio, 1.0)

        observations.append(
            AnnualObservation(
                source_batch=source_batch,
                source_row_index=0,
                admin_area_id=admin_area_id,
                admin_level=boundary.admin_level,
                geo_code=boundary.code,
                geo_name=boundary.name,
                year=year,
                value_mm=value,
                status="",
                valid_area_m2=valid_area_m2,
                coverage_ratio=coverage_ratio,
                valid_pixel_equivalent=pixel_equivalent,
                source_file=source_file,
                spatial_resolution=metadata.resolution_label,
            )
        )

    observations.sort(key=lambda item: item.geo_code)
    if len(observations) != len(boundaries):
        raise ValueError(
            f"zonal result has {len(observations)} areas; "
            f"expected {len(boundaries)}"
        )

    return [
        AnnualObservation(
            source_batch=item.source_batch,
            source_row_index=index,
            admin_area_id=item.admin_area_id,
            admin_level=item.admin_level,
            geo_code=item.geo_code,
            geo_name=item.geo_name,
            year=item.year,
            value_mm=item.value_mm,
            status=item.status,
            valid_area_m2=item.valid_area_m2,
            coverage_ratio=item.coverage_ratio,
            valid_pixel_equivalent=item.valid_pixel_equivalent,
            source_file=item.source_file,
            spatial_resolution=item.spatial_resolution,
        )
        for index, item in enumerate(observations)
    ]


def _required_finite_number(value: object, field: str) -> float:
    if value is None:
        raise ValueError(f"{field} is missing")
    number = float(value)
    if not math.isfinite(number):
        raise ValueError(f"{field} is not finite: {number}")
    return number


def _is_missing_zonal_value(value: object) -> bool:
    """Treat exactextract's None/NaN result as missing raster coverage."""

    if value is None:
        return True
    try:
        return math.isnan(float(value))
    except (TypeError, ValueError):
        return False
