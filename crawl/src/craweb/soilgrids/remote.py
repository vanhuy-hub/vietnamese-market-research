"""
Mục đích:
    Đọc từ xa 18 COG SoilGrids toàn cầu và chỉ lưu cửa sổ bao Việt Nam.

Luồng xử lý:
    Tính bbox từ GeoJSON địa giới, đổi bbox sang CRS từng COG, đọc đúng window qua
    HTTP range request và ghi GeoTIFF vùng Việt Nam theo cấu trúc input pipeline.

Logic lõi:
    Cloud Optimized GeoTIFF cho phép GDAL tải các block cần thiết thay vì tải toàn
    bộ file 75–225 MB. Manifest ghi URL và checksum của subset đã lưu.

Thư viện:
    Standard library: datetime, json, pathlib. Third-party: rasterio.

Input/Output:
    Input: GeoJSON EPSG:4326 và URL SoilGrids chính thức.
    Output: 18 GeoTIFF vùng Việt Nam cùng `remote_manifest.json`.

Lưu ý:
    Cần Internet và GDAL/rasterio có hỗ trợ HTTP. Không ghi đè file trừ khi truyền
    `overwrite=True`; snapshot nguồn được nhận diện bằng URL và thời điểm tải.
"""

from __future__ import annotations

import json
from datetime import datetime, timezone
from pathlib import Path
from typing import Any

from .boundaries import boundary_bounds, load_boundaries
from .discovery import expected_filename, sha256_file
from .models import DEPTHS, SOIL_PROPERTIES


BASE_URL = "https://files.isric.org/soilgrids/latest/data_aggregated/1000m"


def fetch_vietnam_subsets(
    boundary_file: Path,
    output_root: Path,
    expected_area_count: int = 34,
    overwrite: bool = False,
    admin_level: int = 1,
) -> Path:
    try:
        import rasterio
        from rasterio.windows import Window, from_bounds
        from rasterio.warp import transform_bounds
    except ImportError as exc:  # pragma: no cover - phụ thuộc môi trường GIS
        raise RuntimeError("rasterio is required to stream SoilGrids COGs") from exc

    boundaries = load_boundaries(
        boundary_file,
        expected_area_count,
        admin_level,
    )
    bounds_wgs84 = boundary_bounds(boundaries)
    records: list[dict[str, Any]] = []
    environment = {
        "GDAL_DISABLE_READDIR_ON_OPEN": "EMPTY_DIR",
        "GDAL_HTTP_MULTIRANGE": "YES",
        "CPL_VSIL_CURL_ALLOWED_EXTENSIONS": ".tif",
    }

    for soil_property in SOIL_PROPERTIES:
        for depth in DEPTHS:
            name = expected_filename(soil_property.code, depth.code)
            url = f"{BASE_URL}/{soil_property.code}/{name}"
            output_path = output_root / soil_property.code / name
            if output_path.exists() and not overwrite:
                records.append(_existing_record(url, output_path, soil_property.code, depth.code))
                continue
            output_path.parent.mkdir(parents=True, exist_ok=True)
            with rasterio.Env(**environment):
                with rasterio.open(url) as source:
                    if source.crs is None or source.count != 1:
                        raise ValueError(f"remote raster has invalid CRS/bands: {url}")
                    target_bounds = transform_bounds(
                        "EPSG:4326", source.crs, *bounds_wgs84, densify_pts=41,
                    )
                    window = from_bounds(*target_bounds, transform=source.transform)
                    window = window.round_offsets().round_lengths().intersection(
                        Window(0, 0, source.width, source.height)
                    )
                    data = source.read(1, window=window, masked=True)
                    profile = source.profile.copy()
                    profile.update(
                        driver="GTiff", width=data.shape[1], height=data.shape[0],
                        count=1, transform=source.window_transform(window),
                        compress="DEFLATE", tiled=True, BIGTIFF="IF_SAFER",
                    )
                    temporary = output_path.with_suffix(output_path.suffix + ".tmp")
                    with rasterio.open(temporary, "w", **profile) as target:
                        target.write(data.filled(source.nodata), 1)
                    temporary.replace(output_path)
            records.append(_existing_record(url, output_path, soil_property.code, depth.code))

    manifest_path = output_root / "remote_manifest.json"
    payload = {
        "schema_version": 1,
        "created_at": datetime.now(timezone.utc).isoformat(),
        "source_base_url": BASE_URL,
        "access_method": "COG HTTP range request",
        "boundary_file": str(boundary_file.resolve()),
        "admin_level": admin_level,
        "bounds_epsg4326": bounds_wgs84,
        "file_count": len(records),
        "files": records,
    }
    temporary = manifest_path.with_suffix(".json.tmp")
    temporary.write_text(
        json.dumps(payload, ensure_ascii=False, indent=2, sort_keys=True) + "\n",
        encoding="utf-8",
    )
    temporary.replace(manifest_path)
    return manifest_path


def _existing_record(url: str, path: Path, property_code: str, depth_code: str) -> dict[str, Any]:
    return {
        "property": property_code,
        "depth": depth_code,
        "source_url": url,
        "output": str(path.resolve()),
        "size_bytes": path.stat().st_size,
        "sha256": sha256_file(path),
    }
