"""
Mục đích:
    Đọc ranh giới tỉnh hoặc xã/phường từ PostGIS và ghi snapshot GeoJSON.

Luồng xử lý:
    1. Kết nối PostgreSQL bằng DATABASE_URL.
    2. Resolve boundary set theo code.
    3. Lấy polygon theo admin_level ở EPSG:4326 và diện tích geography.
    4. Kiểm tra đủ số khu vực, mã không trùng và geometry hợp lệ ở mức JSON.

Logic lõi:
    Pipeline dùng trực tiếp admin_area_id từ cùng database đích. Điều này loại bỏ
    fuzzy matching tên địa giới và cho phép Gold đánh dấu geography_status=resolved.

Thư viện:
    - json, pathlib: standard library.
    - psycopg: kết nối PostgreSQL/PostGIS (third-party).

Input/Output:
    Input: DATABASE_URL, boundary set code, admin_level và số khu vực mong đợi.
    Output: danh sách BoundaryFeature và snapshot GeoJSON.

Lưu ý:
    Artifact Silver gắn với ID của database đã xuất ranh giới. Go importer sẽ xác
    minh lại ID, code, tên và boundary set trước khi ghi observation.
"""

from __future__ import annotations

import json
from pathlib import Path

from .models import BoundaryFeature


def load_boundaries(
    database_url: str,
    boundary_set_code: str,
    admin_level: int,
    expected_count: int,
) -> list[BoundaryFeature]:
    try:
        import psycopg
    except ImportError as exc:  # pragma: no cover - phụ thuộc môi trường GIS
        raise RuntimeError(
            "psycopg is required; install crawl project dependencies first"
        ) from exc

    query = """
        SELECT
            area.id,
            area.boundary_set_id,
            area.code,
            area.name,
            ST_Area(area.geom::geography) AS area_m2,
            ST_AsGeoJSON(area.geom)::text AS geometry_json
        FROM gis.admin_areas AS area
        JOIN gis.boundary_sets AS boundary_set
          ON boundary_set.id = area.boundary_set_id
        WHERE boundary_set.code = %s
          AND area.admin_level = %s
          AND area.geom IS NOT NULL
          AND NOT ST_IsEmpty(area.geom)
          AND ST_IsValid(area.geom)
        ORDER BY area.code
    """

    with psycopg.connect(database_url) as connection:
        with connection.cursor() as cursor:
            cursor.execute(query, (boundary_set_code, admin_level))
            rows = cursor.fetchall()

    if len(rows) != expected_count:
        raise ValueError(
            f"boundary set {boundary_set_code!r} returned {len(rows)} areas "
            f"at admin_level={admin_level}; expected {expected_count}"
        )

    features: list[BoundaryFeature] = []
    seen_ids: set[int] = set()
    seen_codes: set[str] = set()

    for row in rows:
        admin_area_id = int(row[0])
        boundary_set_id = int(row[1])
        code = str(row[2]).strip()
        name = str(row[3]).strip()
        area_m2 = float(row[4])
        geometry = json.loads(row[5])

        if admin_area_id in seen_ids:
            raise ValueError(f"duplicate admin_area_id: {admin_area_id}")
        if not code or code in seen_codes:
            raise ValueError(f"blank or duplicate area code: {code!r}")
        if not name:
            raise ValueError(f"area {code} has blank name")
        if area_m2 <= 0:
            raise ValueError(f"area {code} has invalid area: {area_m2}")
        if geometry.get("type") not in {"Polygon", "MultiPolygon"}:
            raise ValueError(
                f"area {code} has unsupported geometry type: "
                f"{geometry.get('type')!r}"
            )

        seen_ids.add(admin_area_id)
        seen_codes.add(code)
        features.append(
            BoundaryFeature(
                admin_area_id=admin_area_id,
                boundary_set_id=boundary_set_id,
                admin_level=admin_level,
                code=code,
                name=name,
                area_m2=area_m2,
                geometry=geometry,
            )
        )

    boundary_ids = {feature.boundary_set_id for feature in features}
    if len(boundary_ids) != 1:
        raise ValueError("area rows belong to multiple boundary sets")

    return features


def write_boundary_snapshot(path: Path, features: list[BoundaryFeature]) -> None:
    payload = {
        "type": "FeatureCollection",
        "features": [feature.as_geojson_feature() for feature in features],
    }
    path.parent.mkdir(parents=True, exist_ok=True)
    temporary = path.with_suffix(path.suffix + ".tmp")
    temporary.write_text(
        json.dumps(payload, ensure_ascii=False, sort_keys=True, separators=(",", ":")),
        encoding="utf-8",
    )
    temporary.replace(path)
