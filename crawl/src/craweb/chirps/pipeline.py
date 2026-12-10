"""
Mục đích:
    Điều phối end-to-end raster CHIRPS annual thành Silver CSV có lineage đầy đủ.

Luồng xử lý:
    1. Phát hiện đủ raster theo năm.
    2. Xuất địa giới theo admin_level từ PostGIS và ghi boundary snapshot.
    3. Cắt/sanitize từng raster rồi chạy zonal statistics.
    4. Kiểm tra đủ area × year và ghi observations.csv.
    5. Ghi source_manifest.json, checksum và manifest.json cuối cùng.

Logic lõi:
    Manifest chỉ được ghi trạng thái completed sau khi CSV, source manifest và
    toàn bộ checksum đã hoàn tất. Thư mục `.partial` không được Go importer nhận
    làm artifact chính thức.

Thư viện:
    Standard library: csv, datetime, json, pathlib, shutil.
    Project modules: boundaries, discovery, models và raster.

Input/Output:
    Input: 6 annual TIFF, DATABASE_URL, boundary set code.
    Output: snapshot Silver gồm observations.csv, manifest và raster Việt Nam.

Lưu ý:
    Artifact chứa admin_area_id của database nguồn. Importer bắt buộc kiểm tra lại
    ID/code/name trước khi ghi Silver.
"""

from __future__ import annotations

import csv
import json
from dataclasses import asdict, dataclass
from datetime import datetime, timezone
from pathlib import Path
from typing import Any

from .boundaries import load_boundaries, write_boundary_snapshot
from .discovery import discover_annual_rasters, sha256_file
from .models import AnnualObservation
from .raster import clip_and_sanitize_raster, extract_annual_observations


CSV_COLUMNS = [
    "source_batch",
    "source_row_index",
    "admin_area_id",
    "period_code",
    "period_label",
    "period_year",
    "geo_code",
    "geo_name",
    "geo_level",
    "value",
    "status",
    "dimensions",
]


@dataclass(frozen=True, slots=True)
class PipelineOptions:
    input_dir: Path
    output_root: Path
    years: tuple[int, ...]
    database_url: str
    boundary_set_code: str = "vn_admin_2025_34"
    admin_level: int = 1
    expected_area_count: int = 34


def run_pipeline(options: PipelineOptions) -> Path:
    _validate_options(options)
    rasters = discover_annual_rasters(options.input_dir, options.years)
    boundaries = load_boundaries(
        options.database_url,
        options.boundary_set_code,
        options.admin_level,
        options.expected_area_count,
    )

    stamp = datetime.now(timezone.utc).strftime("%Y%m%dT%H%M%SZ")
    final_dir = options.output_root / stamp
    partial_dir = options.output_root / f"{stamp}.partial"
    if final_dir.exists() or partial_dir.exists():
        raise FileExistsError(f"snapshot output already exists for {stamp}")
    partial_dir.mkdir(parents=True, exist_ok=False)

    boundary_path = partial_dir / "boundaries.geojson"
    write_boundary_snapshot(boundary_path, boundaries)
    boundary_sha256 = sha256_file(boundary_path)

    observations: list[AnnualObservation] = []
    source_files: list[dict[str, Any]] = []
    clipped_dir = partial_dir / "clipped"

    for batch, raster in enumerate(rasters, start=1):
        clipped_path = clipped_dir / f"chirps-v3.0.{raster.year}.vietnam.tif"
        metadata = clip_and_sanitize_raster(
            raster.path,
            clipped_path,
            boundaries,
        )
        annual_rows = extract_annual_observations(
            clipped_path,
            boundaries,
            raster.year,
            batch,
            raster.path.name,
            metadata,
        )
        observations.extend(annual_rows)
        source_files.append(
            {
                "year": raster.year,
                "path": str(raster.path.resolve()),
                "name": raster.path.name,
                "size_bytes": raster.path.stat().st_size,
                "sha256": sha256_file(raster.path),
                "clipped_path": str(clipped_path.relative_to(partial_dir)),
                "clipped_sha256": sha256_file(clipped_path),
                "raster": asdict(metadata),
            }
        )

    _validate_observations(
        observations,
        options.years,
        options.expected_area_count,
    )

    csv_path = partial_dir / "observations.csv"
    _write_observations_csv(csv_path, observations, options.boundary_set_code)

    source_manifest_path = partial_dir / "source_manifest.json"
    _write_json(
        source_manifest_path,
        {
            "schema_version": 1,
            "source": "CHIRPS v3 Final annual global",
            "source_base_url": (
                "https://data.chc.ucsb.edu/products/CHIRPS/v3.0/"
                "annual/global/tifs/"
            ),
            "years": list(options.years),
            "boundary_set_code": options.boundary_set_code,
            "admin_level": options.admin_level,
            "boundary_snapshot": boundary_path.name,
            "boundary_snapshot_sha256": boundary_sha256,
            "source_files": source_files,
            "processing": {
                "statistic": "mean(coverage_weight=area_spherical_m2)",
                "negative_values": "converted_to_nodata",
                "output_unit": "mm",
                "spatial_caveat": (
                    "CHIRPS is a 0.05-degree grid; values are zonal estimates "
                    "and adjacent small areas may share source cells"
                ),
            },
        },
    )

    source_manifest_sha256 = sha256_file(source_manifest_path)
    output_sha256 = sha256_file(csv_path)
    created_at = datetime.now(timezone.utc).isoformat()

    manifest_path = partial_dir / "manifest.json"
    _write_json(
        manifest_path,
        {
            "schema_version": 1,
            "status": "completed",
            "created_at": created_at,
            "source_snapshot": stamp,
            "geography_admin_level": options.admin_level,
            "source": {
                "code": "chc_chirps_v3",
                "name": "CHIRPS v3 Final",
                "publisher": "UCSB Climate Hazards Center",
                "base_url": (
                    "https://data.chc.ucsb.edu/products/CHIRPS/v3.0/"
                ),
                "metadata": {
                    "format": "GeoTIFF",
                    "product": "final",
                    "temporal_resolution": "annual",
                },
            },
            "dataset": {
                "source_database": "CHIRPS v3",
                "source_table": "annual_global_final",
                "title": (
                    "CHIRPS v3 annual precipitation by current Vietnam "
                    "administrative areas"
                ),
                "domain": "climate",
                "dimensions": ["Địa phương", "Năm"],
                "geography_boundary_set_code": options.boundary_set_code,
                "metadata": {
                    "statistic": "area_weighted_mean",
                    "unit": "mm",
                    "years": list(options.years),
                    "supported_admin_levels": [1, 3],
                },
            },
            "source_manifest": source_manifest_path.name,
            "source_manifest_sha256": source_manifest_sha256,
            "source_metadata_sha256": boundary_sha256,
            "output": csv_path.name,
            "output_sha256": output_sha256,
            "batch_count": len(options.years),
            "expected_area_count": options.expected_area_count,
            "expected_cells": len(options.years) * options.expected_area_count,
            "row_count": len(observations),
            "include_nulls": options.admin_level == 3,
            "years": list(options.years),
        },
    )

    partial_dir.replace(final_dir)
    return final_dir


def validate_inputs(options: PipelineOptions) -> dict[str, Any]:
    _validate_options(options)
    rasters = discover_annual_rasters(options.input_dir, options.years)
    boundaries = load_boundaries(
        options.database_url,
        options.boundary_set_code,
        options.admin_level,
        options.expected_area_count,
    )
    return {
        "years": [raster.year for raster in rasters],
        "files": [str(raster.path) for raster in rasters],
        "area_count": len(boundaries),
        "admin_level": options.admin_level,
        "boundary_set_code": options.boundary_set_code,
    }


def _validate_observations(
    observations: list[AnnualObservation],
    years: tuple[int, ...],
    expected_area_count: int,
) -> None:
    expected_rows = len(years) * expected_area_count
    if len(observations) != expected_rows:
        raise ValueError(
            f"Silver observation count is {len(observations)}; "
            f"expected {expected_rows}"
        )

    seen: set[tuple[int, int]] = set()
    counts = {year: 0 for year in years}
    for observation in observations:
        key = (observation.admin_area_id, observation.year)
        if key in seen:
            raise ValueError(f"duplicate area/year observation: {key}")
        seen.add(key)
        if observation.year not in counts:
            raise ValueError(f"unexpected observation year: {observation.year}")
        counts[observation.year] += 1

    invalid = {
        year: count
        for year, count in counts.items()
        if count != expected_area_count
    }
    if invalid:
        raise ValueError(f"area count mismatch by year: {invalid}")


def _write_observations_csv(
    path: Path,
    observations: list[AnnualObservation],
    boundary_set_code: str,
) -> None:
    temporary = path.with_suffix(path.suffix + ".tmp")
    with temporary.open("w", encoding="utf-8", newline="") as file:
        writer = csv.DictWriter(file, fieldnames=CSV_COLUMNS)
        writer.writeheader()
        for observation in sorted(
            observations,
            key=lambda item: (item.year, item.geo_code),
        ):
            dimensions = {
                "admin_level": observation.admin_level,
                "boundary_set_code": boundary_set_code,
                "coverage_ratio": round(observation.coverage_ratio, 8),
                "source_file": observation.source_file,
                "spatial_resolution": observation.spatial_resolution,
                "statistic": "area_weighted_mean",
                "valid_area_m2": round(observation.valid_area_m2, 3),
                "valid_pixel_equivalent": round(
                    observation.valid_pixel_equivalent,
                    6,
                ),
            }
            writer.writerow(
                {
                    "source_batch": observation.source_batch,
                    "source_row_index": observation.source_row_index,
                    "admin_area_id": observation.admin_area_id,
                    "period_code": str(observation.year),
                    "period_label": str(observation.year),
                    "period_year": observation.year,
                    "geo_code": observation.geo_code,
                    "geo_name": observation.geo_name,
                    "geo_level": observation.admin_level,
                    "value": (
                        ""
                        if observation.value_mm is None
                        else f"{observation.value_mm:.6f}"
                    ),
                    "status": observation.status,
                    "dimensions": json.dumps(
                        dimensions,
                        ensure_ascii=False,
                        sort_keys=True,
                        separators=(",", ":"),
                    ),
                }
            )
    temporary.replace(path)


def _write_json(path: Path, payload: dict[str, Any]) -> None:
    temporary = path.with_suffix(path.suffix + ".tmp")
    temporary.write_text(
        json.dumps(payload, ensure_ascii=False, indent=2, sort_keys=True) + "\n",
        encoding="utf-8",
    )
    temporary.replace(path)


def _validate_options(options: PipelineOptions) -> None:
    if options.admin_level not in {1, 3}:
        raise ValueError("CHIRPS admin_level must be 1 or 3")
    if options.expected_area_count <= 0:
        raise ValueError("expected_area_count must be positive")
