"""
Mục đích:
    Đọc GeoJSON ranh giới tỉnh hoặc xã/phường mà không kết nối PostgreSQL.

Luồng xử lý:
    Decode FeatureCollection, lấy `geo_code`/`geo_name`, kiểm tra geometry và ghi
    một boundary snapshot chuẩn hóa vào Silver artifact.

Logic lõi:
    Mã địa giới là khóa ổn định để Go importer ánh xạ sang admin_area_id sau này;
    Python không phụ thuộc ID nội bộ của một database cụ thể.

Thư viện:
    Standard library: json, pathlib.

Input/Output:
    Input: GeoJSON EPSG:4326 chứa Polygon/MultiPolygon của một admin_level.
    Output: danh sách BoundaryFeature và snapshot GeoJSON.

Lưu ý:
    File từ artifact CHIRPS đã có đúng properties `geo_code` và `geo_name`.
"""

from __future__ import annotations

import json
from pathlib import Path
from typing import Any

from .models import BoundaryFeature


def load_boundaries(
    path: Path,
    expected_count: int,
    admin_level: int = 1,
) -> list[BoundaryFeature]:
    path_text = str(path)
    if "<" in path_text or ">" in path_text:
        raise ValueError(
            "boundary path still contains a placeholder; replace "
            "<ward-snapshot> with the completed CHIRPS snapshot directory"
        )
    if not path.is_file():
        raise ValueError(f"boundary GeoJSON does not exist: {path.resolve()}")
    try:
        payload: dict[str, Any] = json.loads(path.read_text(encoding="utf-8"))
    except (OSError, json.JSONDecodeError) as exc:
        raise ValueError(f"cannot read boundary GeoJSON {path}: {exc}") from exc

    if payload.get("type") != "FeatureCollection":
        raise ValueError("boundary file must be a GeoJSON FeatureCollection")
    raw_features = payload.get("features")
    if not isinstance(raw_features, list) or len(raw_features) != expected_count:
        actual = len(raw_features) if isinstance(raw_features, list) else 0
        raise ValueError(f"boundary file has {actual} areas; expected {expected_count}")

    features: list[BoundaryFeature] = []
    seen_codes: set[str] = set()
    for index, feature in enumerate(raw_features):
        properties = feature.get("properties") or {}
        geometry = feature.get("geometry") or {}
        code = str(properties.get("geo_code", "")).strip()
        name = str(properties.get("geo_name", "")).strip()
        try:
            feature_level = int(properties.get("admin_level", 1))
        except (TypeError, ValueError) as exc:
            raise ValueError(f"feature {index} has invalid admin_level") from exc
        if not code or code in seen_codes:
            raise ValueError(f"feature {index} has blank or duplicate geo_code {code!r}")
        if not name:
            raise ValueError(f"area {code} has blank geo_name")
        if feature_level != admin_level:
            raise ValueError(
                f"area {code} has admin_level={feature_level}; "
                f"expected {admin_level}"
            )
        if geometry.get("type") not in {"Polygon", "MultiPolygon"}:
            raise ValueError(f"area {code} has unsupported geometry type")
        seen_codes.add(code)
        features.append(BoundaryFeature(code, name, geometry, feature_level))
    return sorted(features, key=lambda item: item.code)


def write_boundary_snapshot(path: Path, features: list[BoundaryFeature]) -> None:
    payload = {
        "type": "FeatureCollection",
        "name": "vn_admin_2025_34",
        "crs": {"type": "name", "properties": {"name": "EPSG:4326"}},
        "features": [feature.as_geojson_feature() for feature in features],
    }
    path.parent.mkdir(parents=True, exist_ok=True)
    temporary = path.with_suffix(path.suffix + ".tmp")
    temporary.write_text(
        json.dumps(payload, ensure_ascii=False, sort_keys=True, separators=(",", ":")),
        encoding="utf-8",
    )
    temporary.replace(path)


def boundary_bounds(features: list[BoundaryFeature]) -> tuple[float, float, float, float]:
    """Trả bbox EPSG:4326 bao toàn bộ polygon, kể cả MultiPolygon."""

    coordinates: list[tuple[float, float]] = []

    def collect(value: Any) -> None:
        if (
            isinstance(value, list)
            and len(value) >= 2
            and isinstance(value[0], (int, float))
            and isinstance(value[1], (int, float))
        ):
            coordinates.append((float(value[0]), float(value[1])))
            return
        if isinstance(value, list):
            for child in value:
                collect(child)

    for feature in features:
        collect(feature.geometry.get("coordinates"))
    if not coordinates:
        raise ValueError("boundary GeoJSON contains no coordinates")
    xs, ys = zip(*coordinates)
    return min(xs), min(ys), max(xs), max(ys)
