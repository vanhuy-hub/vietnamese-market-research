"""
Mục đích:
    Điều phối end-to-end 18 raster SoilGrids thành Silver CSV 0–30 cm.

Luồng xử lý:
    1. Kiểm tra đủ raster và polygon theo admin_level.
    2. Cắt từng raster, tính mean theo địa giới và quy đổi đơn vị.
    3. Gộp ba tầng sâu theo độ dày 5/10/15 cm.
    4. Ghi observations.csv, boundary snapshot, source manifest và checksum.

Logic lõi:
    Trung bình 0–30 cm được cân theo độ dày tầng; mỗi thuộc tính tạo đúng một
    observation cho mỗi địa giới. Dữ liệu đất là snapshot tĩnh nên period để trống.

Thư viện:
    Standard library: csv, dataclasses, datetime, json, pathlib.
    Project modules: boundaries, discovery, models, raster.

Input/Output:
    Input: GeoTIFF SoilGrids và GeoJSON địa giới EPSG:4326.
    Output: Silver artifact cùng lineage/checksum đầy đủ.

Lưu ý:
    Thư mục `.partial` chỉ được đổi thành snapshot hoàn chỉnh sau mọi validation.
"""

from __future__ import annotations

import csv
import json
from dataclasses import asdict, dataclass
from datetime import datetime, timezone
from pathlib import Path
from typing import Any

from .boundaries import load_boundaries, write_boundary_snapshot
from .discovery import discover_rasters, sha256_file
from .models import DEPTHS, SOIL_PROPERTIES, SoilObservation
from .raster import extract_area_means


CSV_COLUMNS = [
    "source_batch", "source_row_index", "period_code", "period_label",
    "period_year", "geo_code", "geo_name", "geo_level", "value", "status",
    "dimensions",
]


@dataclass(frozen=True, slots=True)
class PipelineOptions:
    input_root: Path
    boundary_file: Path
    output_root: Path
    boundary_set_code: str = "vn_admin_2025_34"
    admin_level: int = 1
    expected_area_count: int = 34
    property_codes: tuple[str, ...] = tuple(item.code for item in SOIL_PROPERTIES)
    depth_codes: tuple[str, ...] = tuple(item.code for item in DEPTHS)


def validate_inputs(options: PipelineOptions) -> dict[str, Any]:
    _validate_options(options)
    properties, depths, target_depth = _selected_catalog(options)
    rasters = discover_rasters(options.input_root, options.property_codes, options.depth_codes)
    boundaries = load_boundaries(
        options.boundary_file,
        options.expected_area_count,
        options.admin_level,
    )
    return {
        "raster_count": len(rasters),
        "area_count": len(boundaries),
        "admin_level": options.admin_level,
        "properties": [item.code for item in properties],
        "depths": [item.code for item in depths],
        "target_depth": target_depth,
        "boundary_set_code": options.boundary_set_code,
    }


def run_pipeline(options: PipelineOptions) -> Path:
    _validate_options(options)
    properties, depths, target_depth = _selected_catalog(options)
    rasters = discover_rasters(options.input_root, options.property_codes, options.depth_codes)
    boundaries = load_boundaries(
        options.boundary_file,
        options.expected_area_count,
        options.admin_level,
    )
    stamp = datetime.now(timezone.utc).strftime("%Y%m%dT%H%M%SZ")
    final_dir = options.output_root / stamp
    partial_dir = options.output_root / f"{stamp}.partial"
    if final_dir.exists() or partial_dir.exists():
        raise FileExistsError(f"snapshot output already exists for {stamp}")
    partial_dir.mkdir(parents=True, exist_ok=False)

    boundary_path = partial_dir / "boundaries.geojson"
    write_boundary_snapshot(boundary_path, boundaries)
    boundary_sha = sha256_file(boundary_path)
    raw_values: dict[tuple[str, str, str], float | None] = {}
    source_files: list[dict[str, Any]] = []

    for raster_file in rasters:
        clipped_path = (
            partial_dir / "clipped" / raster_file.property_code /
            raster_file.path.name
        )
        means, metadata = extract_area_means(
            raster_file.path, clipped_path, boundaries,
        )
        soil_property = next(
            item for item in SOIL_PROPERTIES if item.code == raster_file.property_code
        )
        for geo_code, raw_mean in means.items():
            raw_values[(raster_file.property_code, raster_file.depth_code, geo_code)] = (
                None
                if raw_mean is None
                else raw_mean / soil_property.conversion_factor
            )
        source_files.append(
            {
                "property": raster_file.property_code,
                "depth": raster_file.depth_code,
                "path": str(raster_file.path.resolve()),
                "name": raster_file.path.name,
                "size_bytes": raster_file.path.stat().st_size,
                "sha256": sha256_file(raster_file.path),
                "clipped_path": str(clipped_path.relative_to(partial_dir)),
                "clipped_sha256": sha256_file(clipped_path),
                "raster": asdict(metadata),
            }
        )

    observations = _combine_depths(raw_values, boundaries, properties, depths)
    _validate_observations(observations, options.expected_area_count, properties)
    csv_path = partial_dir / "observations.csv"
    _write_csv(csv_path, observations, options.boundary_set_code)

    source_manifest_path = partial_dir / "source_manifest.json"
    _write_json(
        source_manifest_path,
        {
            "schema_version": 1,
            "source": "ISRIC SoilGrids 2.0 aggregated 1000 m mean",
            "source_base_url": "https://files.isric.org/soilgrids/latest/data_aggregated/1000m/",
            "properties": [asdict(item) for item in properties],
            "depths": [asdict(item) for item in depths],
            "target_depth": target_depth,
            "boundary_set_code": options.boundary_set_code,
            "admin_level": options.admin_level,
            "boundary_snapshot": boundary_path.name,
            "boundary_snapshot_sha256": boundary_sha,
            "source_files": source_files,
            "processing": {
                "zonal_statistic": "mean",
                "depth_aggregation": (
                    "none" if len(depths) == 1 else "thickness_weighted_mean"
                ),
                "negative_values": "converted_to_nodata",
                "no_coverage": "null_value_with_status",
                "spatial_caveat": (
                    "SoilGrids is a 1000 m grid; values are zonal estimates "
                    "and adjacent small areas may share source cells"
                ),
            },
        },
    )
    manifest_path = partial_dir / "manifest.json"
    source_manifest_sha = sha256_file(source_manifest_path)
    output_sha = sha256_file(csv_path)
    _write_json(
        manifest_path,
        {
            "schema_version": 1,
            "status": "completed",
            "created_at": datetime.now(timezone.utc).isoformat(),
            "source_snapshot": stamp,
            "geography_admin_level": options.admin_level,
            "source": {
                "code": "isric_soilgrids",
                "name": "ISRIC SoilGrids 2.0",
                "publisher": "ISRIC - World Soil Information",
                "base_url": "https://files.isric.org/soilgrids/latest/",
                "metadata": {"license": "CC BY 4.0", "resolution_m": 1000},
            },
            "dataset": {
                "source_database": "SoilGrids 2.0",
                "source_table": f"soil_{target_depth.replace('-', '_')}_mean_1000m",
                "title": (
                    f"SoilGrids {target_depth} properties by current Vietnam "
                    "administrative areas"
                ),
                "domain": "soil",
                "dimensions": ["soil_property", "depth", "prediction", "resolution_m"],
                "geography_boundary_set_code": options.boundary_set_code,
                "metadata": {
                    "depth": target_depth, "prediction": "mean",
                    "resolution_m": 1000,
                    "supported_admin_levels": [1, 3],
                    "depth_aggregation": (
                        "none" if len(depths) == 1 else "thickness_weighted_mean"
                    ),
                },
            },
            "source_manifest": source_manifest_path.name,
            "source_manifest_sha256": source_manifest_sha,
            "source_metadata_sha256": boundary_sha,
            "output": csv_path.name,
            "output_sha256": output_sha,
            "batch_count": len(properties),
            "property_codes": [item.code for item in properties],
            "expected_area_count": options.expected_area_count,
            "expected_cells": len(properties) * options.expected_area_count,
            "row_count": len(observations),
            "include_nulls": options.admin_level == 3,
        },
    )
    partial_dir.replace(final_dir)
    return final_dir


def _combine_depths(
    raw_values: dict[tuple[str, str, str], float | None],
    boundaries: list[Any],
    properties: tuple[Any, ...],
    depths: tuple[Any, ...],
) -> list[SoilObservation]:
    observations: list[SoilObservation] = []
    total_depth = sum(item.thickness_cm for item in depths)
    for batch, soil_property in enumerate(properties, start=1):
        source_names = tuple(
            f"{soil_property.code}_{depth.code}_mean_1000.tif" for depth in depths
        )
        for row_index, boundary in enumerate(boundaries):
            weighted = 0.0
            missing_coverage = False
            for depth in depths:
                key = (soil_property.code, depth.code, boundary.code)
                if key not in raw_values:
                    raise ValueError(f"missing zonal value for {key}")
                value = raw_values[key]
                if value is None:
                    missing_coverage = True
                    break
                weighted += value * depth.thickness_cm / total_depth
            observations.append(
                SoilObservation(
                    batch, row_index, boundary.code, boundary.name,
                    boundary.admin_level,
                    soil_property.code, soil_property.label, soil_property.unit,
                    None if missing_coverage else weighted,
                    "no_coverage" if missing_coverage else "",
                    source_names,
                )
            )
    return observations


def _validate_observations(
    observations: list[SoilObservation],
    area_count: int,
    properties: tuple[Any, ...],
) -> None:
    expected = len(properties) * area_count
    if len(observations) != expected:
        raise ValueError(f"observation count is {len(observations)}; expected {expected}")
    seen: set[tuple[str, str]] = set()
    for item in observations:
        key = (item.property_code, item.geo_code)
        if key in seen or (item.value is not None and item.value < 0):
            raise ValueError(f"duplicate or invalid observation {key}")
        if item.value is None and item.status != "no_coverage":
            raise ValueError(f"null observation must be no_coverage: {key}")
        if item.value is not None and item.status == "no_coverage":
            raise ValueError(f"no_coverage observation must be null: {key}")
        if item.property_code == "phh2o" and item.value is not None and item.value > 14:
            raise ValueError(f"pH exceeds 14 for area {item.geo_code}")
        if (
            item.property_code in {"clay", "sand", "silt"}
            and item.value is not None
            and item.value > 100
        ):
            raise ValueError(f"texture percentage exceeds 100 for {key}")
        seen.add(key)


def _write_csv(path: Path, observations: list[SoilObservation], boundary_set_code: str) -> None:
    temporary = path.with_suffix(path.suffix + ".tmp")
    with temporary.open("w", encoding="utf-8", newline="") as file:
        writer = csv.DictWriter(file, fieldnames=CSV_COLUMNS)
        writer.writeheader()
        for item in observations:
            dimensions = {
                "admin_level": item.admin_level,
                "boundary_set_code": boundary_set_code,
                "soil_property": {"code": item.property_code, "label": item.property_label},
                "depth": {"code": _observation_depth(item), "label": _observation_depth(item)},
                "prediction": "mean",
                "resolution_m": 1000,
                "unit": item.unit,
                "depth_aggregation": (
                    "none" if len(item.source_files) == 1 else "thickness_weighted_mean"
                ),
                "source_files": list(item.source_files),
            }
            writer.writerow(
                {
                    "source_batch": item.source_batch,
                    "source_row_index": item.source_row_index,
                    "period_code": "", "period_label": "", "period_year": "",
                    "geo_code": item.geo_code, "geo_name": item.geo_name,
                    "geo_level": item.admin_level,
                    "value": "" if item.value is None else f"{item.value:.6f}",
                    "status": item.status,
                    "dimensions": json.dumps(dimensions, ensure_ascii=False, sort_keys=True, separators=(",", ":")),
                }
            )
    temporary.replace(path)


def _selected_catalog(
    options: PipelineOptions,
) -> tuple[tuple[Any, ...], tuple[Any, ...], str]:
    properties = tuple(item for item in SOIL_PROPERTIES if item.code in options.property_codes)
    depths = tuple(item for item in DEPTHS if item.code in options.depth_codes)
    if len(properties) != len(options.property_codes) or not properties:
        raise ValueError("property list contains unsupported or duplicate codes")
    if not depths or len(depths) != len(options.depth_codes):
        raise ValueError("depth list contains unsupported or duplicate codes")
    depth_codes = tuple(item.code for item in depths)
    if depth_codes == ("0-5cm",):
        return properties, depths, "0-5cm"
    if depth_codes == tuple(item.code for item in DEPTHS):
        return properties, depths, "0-30cm"
    raise ValueError("supported depth modes are 0-5cm only or all 0-30cm layers")


def _observation_depth(item: SoilObservation) -> str:
    return "0-5cm" if len(item.source_files) == 1 else "0-30cm"


# Giữ alias cho test/caller cũ của pipeline đầy đủ 0–30 cm.
def _combine_topsoil(raw_values: dict[tuple[str, str, str], float | None], boundaries: list[Any]) -> list[SoilObservation]:
    return _combine_depths(raw_values, boundaries, SOIL_PROPERTIES, DEPTHS)


def _write_json(path: Path, payload: dict[str, Any]) -> None:
    temporary = path.with_suffix(path.suffix + ".tmp")
    temporary.write_text(
        json.dumps(payload, ensure_ascii=False, indent=2, sort_keys=True) + "\n",
        encoding="utf-8",
    )
    temporary.replace(path)


def _validate_options(options: PipelineOptions) -> None:
    if options.admin_level not in {1, 3}:
        raise ValueError("SoilGrids admin_level must be 1 or 3")
    if options.expected_area_count <= 0:
        raise ValueError("expected_area_count must be positive")
