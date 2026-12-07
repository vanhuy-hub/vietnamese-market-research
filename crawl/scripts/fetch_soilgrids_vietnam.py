"""
Mục đích:
    CLI tải theo HTTP range chỉ phần Việt Nam của 18 COG SoilGrids toàn cầu.

Luồng xử lý:
    Đọc boundary GeoJSON, tính bbox và gọi remote.fetch_vietnam_subsets.

Logic lõi:
    Không tải toàn bộ raster; rasterio/GDAL chỉ đọc các block giao bbox Việt Nam.

Thư viện:
    Standard library: argparse, pathlib. Third-party gián tiếp: rasterio.

Input/Output:
    Input: GeoJSON 34 tỉnh và Internet.
    Output: data/soilgrids/vietnam/<property>/*.tif.

Lưu ý:
    `--overwrite` tải lại file đã tồn tại; mặc định tái sử dụng file hợp lệ sẵn có.
"""

from __future__ import annotations

import argparse
from pathlib import Path

from craweb.soilgrids.remote import fetch_vietnam_subsets


def main() -> None:
    parser = argparse.ArgumentParser(description="Stream Vietnam subsets from SoilGrids COGs.")
    parser.add_argument("--boundary-file", type=Path, required=True)
    parser.add_argument("--output-dir", type=Path, default=Path("data/soilgrids/vietnam"))
    parser.add_argument("--expected-areas", type=int, default=34)
    parser.add_argument("--overwrite", action="store_true")
    args = parser.parse_args()
    manifest = fetch_vietnam_subsets(
        args.boundary_file, args.output_dir, args.expected_areas, args.overwrite,
    )
    print(f"SoilGrids Vietnam subsets ready: {manifest}")


if __name__ == "__main__":
    main()
