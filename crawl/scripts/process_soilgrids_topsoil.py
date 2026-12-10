"""
Mục đích:
    CLI tạo Silver artifact SoilGrids cho tỉnh hoặc xã/phường hiện hành.

Luồng xử lý:
    Parse đường dẫn, kiểm tra input hoặc gọi pipeline raster đầy đủ.

Logic lõi:
    CLI không đọc DATABASE_URL; boundary GeoJSON là dependency không gian duy nhất.

Thư viện:
    Standard library: argparse, json, pathlib. Project module: soilgrids.pipeline.

Input/Output:
    Input: TIFF vùng Việt Nam và GeoJSON địa giới cùng admin_level.
    Output: data/silver/soilgrids/<snapshot>/.

Lưu ý:
    `--validate-only` không mở raster, chỉ kiểm tra tên file và GeoJSON.
"""

from __future__ import annotations

import argparse
import json
from pathlib import Path

from craweb.soilgrids.pipeline import PipelineOptions, run_pipeline, validate_inputs


def parse_args() -> argparse.Namespace:
    parser = argparse.ArgumentParser(description="Process SoilGrids topsoil into Silver.")
    parser.add_argument("--input-dir", type=Path, default=Path("data/soilgrids/vietnam"))
    parser.add_argument("--boundary-file", type=Path, required=True)
    parser.add_argument("--output-dir", type=Path, default=Path("data/silver/soilgrids"))
    parser.add_argument("--boundary-set", default="vn_admin_2025_34")
    parser.add_argument("--admin-level", type=int, choices=(1, 3), default=1)
    parser.add_argument(
        "--expected-areas",
        type=int,
        default=None,
        help="Expected area count; defaults to 34 for level 1 and 3321 for level 3",
    )
    parser.add_argument(
        "--properties",
        default="phh2o,cec,clay,sand,silt,soc",
        help="comma-separated SoilGrids property codes",
    )
    parser.add_argument(
        "--depths",
        default="0-5cm,5-15cm,15-30cm",
        help="0-5cm or the full 0-5cm,5-15cm,15-30cm set",
    )
    parser.add_argument("--validate-only", action="store_true")
    return parser.parse_args()


def main() -> None:
    args = parse_args()
    expected_areas = args.expected_areas
    if expected_areas is None:
        expected_areas = {1: 34, 3: 3321}[args.admin_level]
    if expected_areas <= 0:
        raise SystemExit("--expected-areas must be positive")
    options = PipelineOptions(
        input_root=args.input_dir,
        boundary_file=args.boundary_file,
        output_root=args.output_dir,
        boundary_set_code=args.boundary_set,
        admin_level=args.admin_level,
        expected_area_count=expected_areas,
        property_codes=tuple(
            item.strip() for item in args.properties.split(",") if item.strip()
        ),
        depth_codes=tuple(
            item.strip() for item in args.depths.split(",") if item.strip()
        ),
    )
    if args.validate_only:
        print(json.dumps(validate_inputs(options), ensure_ascii=False, indent=2))
        return
    artifact = run_pipeline(options)
    print(f"Silver SoilGrids artifact: {artifact}")
    print(
        f"Rows: {len(options.property_codes) * options.expected_area_count} "
        f"(admin_level={options.admin_level})"
    )


if __name__ == "__main__":
    main()
