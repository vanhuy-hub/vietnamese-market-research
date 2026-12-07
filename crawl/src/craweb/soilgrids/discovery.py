"""
Mục đích:
    Phát hiện đúng 18 raster SoilGrids mean 1000 m và tính checksum nguồn.

Luồng xử lý:
    Duyệt sáu thư mục thuộc tính, kiểm tra ba tên file độ sâu bắt buộc và từ chối
    file rỗng; các lớp sâu hơn hoặc thuộc tính ngoài phạm vi không được sử dụng.

Logic lõi:
    Contract tên file cố định ngăn việc vô tình trộn 250 m, quantile hoặc độ sâu
    khác vào cùng một snapshot Silver.

Thư viện:
    Standard library: hashlib, pathlib.

Input/Output:
    Input: root chứa `phh2o/`, `cec/`, `clay/`, `sand/`, `silt/`, `soc/`.
    Output: 18 RasterFile theo thứ tự thuộc tính và độ sâu.

Lưu ý:
    Pipeline không tự tải dữ liệu mạng; người dùng chủ động đặt file nguồn.
"""

from __future__ import annotations

import hashlib
from pathlib import Path

from .models import DEPTHS, SOIL_PROPERTIES, RasterFile


def expected_filename(property_code: str, depth_code: str) -> str:
    return f"{property_code}_{depth_code}_mean_1000.tif"


def discover_rasters(
    input_root: Path,
    property_codes: tuple[str, ...] | None = None,
    depth_codes: tuple[str, ...] | None = None,
) -> list[RasterFile]:
    if not input_root.is_dir():
        raise FileNotFoundError(f"SoilGrids input directory does not exist: {input_root}")

    selected_properties = _select_codes(
        property_codes,
        tuple(item.code for item in SOIL_PROPERTIES),
        "property",
    )
    selected_depths = _select_codes(
        depth_codes,
        tuple(item.code for item in DEPTHS),
        "depth",
    )
    rasters: list[RasterFile] = []
    missing: list[str] = []
    for soil_property in SOIL_PROPERTIES:
        if soil_property.code not in selected_properties:
            continue
        for depth in DEPTHS:
            if depth.code not in selected_depths:
                continue
            name = expected_filename(soil_property.code, depth.code)
            nested = input_root / soil_property.code / name
            flat = input_root / name
            candidates = [path for path in (nested, flat) if path.is_file()]
            if not candidates:
                missing.append(str(nested))
                continue
            if len(candidates) > 1:
                raise ValueError(f"duplicate SoilGrids raster locations for {name}")
            path = candidates[0]
            if path.stat().st_size <= 0:
                raise ValueError(f"SoilGrids raster is empty: {path}")
            rasters.append(RasterFile(soil_property.code, depth.code, path))

    if missing:
        preview = "\n- ".join(missing[:6])
        suffix = f"\n... and {len(missing) - 6} more" if len(missing) > 6 else ""
        raise FileNotFoundError(f"missing {len(missing)} SoilGrids rasters:\n- {preview}{suffix}")
    return rasters


def _select_codes(
    requested: tuple[str, ...] | None,
    supported: tuple[str, ...],
    label: str,
) -> tuple[str, ...]:
    if requested is None:
        return supported
    normalized = tuple(item.strip() for item in requested if item.strip())
    if not normalized or len(set(normalized)) != len(normalized):
        raise ValueError(f"{label} list is empty or contains duplicates")
    unknown = sorted(set(normalized) - set(supported))
    if unknown:
        raise ValueError(f"unsupported SoilGrids {label} codes: {unknown}")
    return tuple(item for item in supported if item in normalized)


def sha256_file(path: Path) -> str:
    hasher = hashlib.sha256()
    with path.open("rb") as file:
        for chunk in iter(lambda: file.read(1024 * 1024), b""):
            hasher.update(chunk)
    return hasher.hexdigest()
