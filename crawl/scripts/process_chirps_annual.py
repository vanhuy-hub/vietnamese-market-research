"""
Mục đích:
    CLI tạo Silver artifact lượng mưa năm CHIRPS cho tỉnh hoặc xã/phường.

Luồng xử lý:
    Parse tham số, đọc DATABASE_URL, validate input hoặc gọi pipeline đầy đủ.

Logic lõi:
    --validate-only chỉ kiểm tra đủ file và đủ polygon, không tạo raster/CSV.
    Chế độ thường tạo snapshot hoàn chỉnh có thể truyền cho import-chirps.

Thư viện:
    Standard library: argparse, json, os, pathlib.
    Project module: craweb.chirps.pipeline.

Input/Output:
    Input mặc định: data/chirps/chirps-v3.0.YYYY.tif, năm 2020-2025.
    Output mặc định: data/silver/chirps/<snapshot>/.

Lưu ý:
    Cần cài dependencies của crawl project và cấu hình DATABASE_URL tới database
    đã import boundary set vn_admin_2025_34.
"""

from __future__ import annotations

import argparse
import json
import os
from pathlib import Path

from craweb.chirps.discovery import parse_year_range
from craweb.chirps.pipeline import PipelineOptions, run_pipeline, validate_inputs
from craweb.env import load_project_env


def parse_args() -> argparse.Namespace:
    parser = argparse.ArgumentParser(
        description="Process CHIRPS annual rainfall into a Silver artifact.",
    )
    parser.add_argument("--input-dir", type=Path, default=Path("data/chirps"))
    parser.add_argument(
        "--output-dir",
        type=Path,
        default=Path("data/silver/chirps"),
    )
    parser.add_argument("--years", default="2020-2025")
    parser.add_argument("--boundary-set", default="vn_admin_2025_34")
    parser.add_argument("--admin-level", type=int, choices=(1, 3), default=1)
    parser.add_argument(
        "--expected-areas",
        type=int,
        default=None,
        help="Expected area count; defaults to 34 for level 1 and 3321 for level 3",
    )
    parser.add_argument(
        "--database-url",
        default=os.environ.get("DATABASE_URL", ""),
    )
    parser.add_argument("--validate-only", action="store_true")
    return parser.parse_args()


def main() -> None:
    load_project_env()
    args = parse_args()
    if not args.database_url.strip():
        raise SystemExit(
            "DATABASE_URL is required; set the environment variable or use "
            "--database-url"
        )
    expected_areas = args.expected_areas
    if expected_areas is None:
        expected_areas = {1: 34, 3: 3321}[args.admin_level]
    if expected_areas <= 0:
        raise SystemExit("--expected-areas must be positive")

    options = PipelineOptions(
        input_dir=args.input_dir,
        output_root=args.output_dir,
        years=parse_year_range(args.years),
        database_url=args.database_url,
        boundary_set_code=args.boundary_set,
        admin_level=args.admin_level,
        expected_area_count=expected_areas,
    )

    if args.validate_only:
        report = validate_inputs(options)
        print(json.dumps(report, ensure_ascii=False, indent=2))
        return

    artifact_dir = run_pipeline(options)
    print(f"Silver CHIRPS artifact: {artifact_dir}")
    print(
        f"Rows: {len(options.years) * options.expected_area_count} "
        f"(admin_level={options.admin_level})"
    )


if __name__ == "__main__":
    main()
