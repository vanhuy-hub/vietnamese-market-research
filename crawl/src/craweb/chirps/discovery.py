"""
Mục đích:
    Phát hiện đúng các file lượng mưa năm CHIRPS v3 và tính checksum nguồn.

Luồng xử lý:
    1. Quét thư mục input không đệ quy.
    2. Chỉ nhận tên chirps-v3.0.YYYY.tif/.tiff/.cog.
    3. Bỏ qua file tháng có dạng YYYY.MM.cog.
    4. Bảo đảm mỗi năm yêu cầu có đúng một file.

Logic lõi:
    Tên file là contract quan trọng vì năm trong tên được dùng làm period_year.
    Pipeline dừng nếu thiếu hoặc trùng năm thay vì âm thầm tạo chuỗi thời gian
    không đầy đủ.

Thư viện:
    Standard library: hashlib, pathlib, re.

Input/Output:
    Input: thư mục raster và danh sách năm.
    Output: danh sách RasterFile sắp xếp tăng dần theo năm.

Lưu ý:
    File tháng hiện có trong data/chirps không được coi là annual raster.
"""

from __future__ import annotations

import hashlib
import re
from pathlib import Path
from typing import Iterable

from .models import RasterFile


ANNUAL_FILE_PATTERN = re.compile(
    r"^chirps-v3\.0\.(?P<year>\d{4})\.(?:tif|tiff|cog)$",
    re.IGNORECASE,
)


def parse_year_range(value: str) -> tuple[int, ...]:
    """Parse ``2020-2025`` hoặc ``2020,2022,2025`` thành tuple năm."""

    value = value.strip()
    if not value:
        raise ValueError("year range is blank")

    if "," in value:
        years = tuple(int(item.strip()) for item in value.split(","))
    elif "-" in value:
        start_text, end_text = value.split("-", maxsplit=1)
        start = int(start_text.strip())
        end = int(end_text.strip())
        if end < start:
            raise ValueError("year range end must be greater than or equal to start")
        years = tuple(range(start, end + 1))
    else:
        years = (int(value),)

    if len(set(years)) != len(years):
        raise ValueError("year list contains duplicates")
    if any(year < 1981 or year > 2200 for year in years):
        raise ValueError("CHIRPS year must be between 1981 and 2200")

    return tuple(sorted(years))


def discover_annual_rasters(
    input_dir: Path,
    years: Iterable[int],
) -> list[RasterFile]:
    requested = tuple(sorted(set(years)))
    if not requested:
        raise ValueError("at least one year is required")
    if not input_dir.is_dir():
        raise FileNotFoundError(f"CHIRPS input directory does not exist: {input_dir}")

    found: dict[int, Path] = {}
    for path in sorted(input_dir.iterdir()):
        if not path.is_file():
            continue

        match = ANNUAL_FILE_PATTERN.fullmatch(path.name)
        if match is None:
            continue

        year = int(match.group("year"))
        if year not in requested:
            continue
        if year in found:
            raise ValueError(
                f"multiple CHIRPS annual rasters found for {year}: "
                f"{found[year].name}, {path.name}"
            )
        if path.stat().st_size <= 0:
            raise ValueError(f"CHIRPS raster is empty: {path}")
        found[year] = path

    missing = [year for year in requested if year not in found]
    if missing:
        expected = ", ".join(f"chirps-v3.0.{year}.tif" for year in missing)
        raise FileNotFoundError(
            "missing CHIRPS annual rasters for years "
            f"{missing}; expected files such as: {expected}"
        )

    return [RasterFile(year=year, path=found[year]) for year in requested]


def sha256_file(path: Path) -> str:
    hasher = hashlib.sha256()
    with path.open("rb") as file:
        for chunk in iter(lambda: file.read(1024 * 1024), b""):
            hasher.update(chunk)
    return hasher.hexdigest()
