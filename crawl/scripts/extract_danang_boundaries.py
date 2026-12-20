import json
import re
from pathlib import Path
from urllib.parse import urljoin
from urllib.request import urlopen
import argparse
import hashlib
from datetime import datetime, timezone
from tempfile import TemporaryDirectory

HOME = "https://bando.danang.gov.vn/"
# Giữ các import khác của script cũ.
REPO = Path(__file__).resolve().parents[2]
OUT = REPO / "backend" / "data" / "danang-boundary-staging"
CATALOG = REPO / "backend" / "data" / "geojson" / "48_da_nang"
DECODER = json.JSONDecoder()

# 1. Tải trang chủ, tìm đúng tệp JS mà trang đang dùng.
def read_text(url):
    with urlopen(url, timeout=30) as response:
        return response.read().decode("utf-8")

def load_source():
    html = read_text(HOME)
    match = re.search(r'src="(/assets/index-[A-Za-z0-9_-]+\.js)"', html)
    if not match:
        raise ValueError("Không tìm thấy tệp JS chính")
    url = urljoin(HOME, match[1])
    print(f"Nguồn: {url}")
    return url, read_text(url)

# 2. Tách mã, tên và mảng tọa độ của TỪNG Feature.
def read_wards(js):
    header = re.compile(
        r'\{type:"Feature",properties:\{ma_xa:(\d+),'
        r'ten_xa:("(?:\\.|[^"\\])*")[^{}]*?\bma_tinh:(\d+)'
        r'[^{}]*\},geometry:\{coordinates:'
    )
    wards = {}
    for match in header.finditer(js):
        code, name, city_code = match.groups()
        if city_code != "48":
            continue
        coords, end = DECODER.raw_decode(js, match.end())
        if not js.startswith(',type:"MultiPolygon"}}', end):
            raise ValueError(f"Sai cấu trúc hình học: xã/phường {code}")
        if code in wards:
            raise ValueError(f"Trùng mã: {code}")
        wards[code] = feature(
            {"ward_code": code, "ward_name": json.loads(name), "city_code": city_code},
            coords,
        )
    if len(wards) != 94 or "20333" not in wards:
        raise ValueError(f"Chờ 94 mã, có Hoàng Sa 20333; hiện đọc được {len(wards)} mã")
    return wards

# 3. Ranh giới thành phố nằm riêng trong mảng paths.
def read_city(js):
    matches = list(re.finditer(r'"level":1,"code":"48"[^{}]{0,200}?"paths":', js))
    if len(matches) != 1:
        raise ValueError("Không nhận diện được đúng một bản ghi thành phố mã 48")
    paths, _ = DECODER.raw_decode(js, matches[0].end())
    unique = {}
    for ring in paths:
        unique.setdefault(tuple(map(tuple, ring)), ring)
    print(f"Thành phố: {len(paths)} vòng gốc, {len(unique)} vòng khác nhau")
    return feature(
        {"city_code": "48", "city_name": "Đà Nẵng"},
        [[ring] for ring in unique.values()],
    )

# 4. Kiểm tra cấu trúc rồi đóng gói thành GeoJSON.
def feature(properties, coords):
    if not coords or any(
        not polygon or any(len(ring) < 4 or ring[0] != ring[-1] for ring in polygon)
        for polygon in coords
    ):
        raise ValueError(f"Vòng tọa độ rỗng hoặc không khép kín: {properties}")
    return {
        "type": "Feature",
        "properties": properties,
        "geometry": {"type": "MultiPolygon", "coordinates": coords},
    }

def write_geojson(path, features):
    path.parent.mkdir(parents=True, exist_ok=True)
    data = {"type": "FeatureCollection", "features": list(features)}
    path.write_text(json.dumps(data, ensure_ascii=False, allow_nan=False), encoding="utf-8")

def read_metadata(path):
    data = json.loads(path.read_text(encoding="utf-8-sig"))
    items = data["features"]
    if data["type"] != "FeatureCollection" or len(items) != 1:
        raise ValueError(f"Catalog phải có đúng 1 Feature: {path}")
    props = items[0]["properties"]
    result = {key: str(props[key]).strip() for key in ("code", "name", "fullName")}
    if not all(result.values()) or not result["code"].isascii() or not result["code"].isdigit():
        raise ValueError(f"Mã hoặc tên hành chính không hợp lệ: {path}")
    return result


def read_ward_catalog():
    result = {}
    for path in sorted((CATALOG / "wards").glob("*.geojson")):
        props = read_metadata(path)
        code = props["code"]
        if code in result:
            raise ValueError(f"Catalog trùng mã {code}")
        if not props["fullName"].startswith(("Phường ", "Xã ", "Đặc khu ")):
            raise ValueError(f"Catalog thiếu loại đơn vị cho mã {code}")
        result[code] = props
    return result


def main():
    parser = argparse.ArgumentParser(description="Xuất địa giới Đà Nẵng cho Go.")
    parser.add_argument("--output-dir", type=Path, default=OUT)
    parser.add_argument("--validate-only", action="store_true")
    args = parser.parse_args()

    source_url, js = load_source()
    fetched_at = datetime.now(timezone.utc).isoformat()
    wards = read_wards(js)
    city = read_city(js)

    catalog = read_ward_catalog()
    if set(wards) != set(catalog):
        missing = sorted(set(catalog) - set(wards))
        unexpected = sorted(set(wards) - set(catalog))
        raise ValueError(f"Lệch mã hành chính: thiếu={missing}, dư={unexpected}")

    city_meta = read_metadata(CATALOG / "48_da_nang.geojson")
    if city_meta["code"] != "48" or not city_meta["fullName"].startswith("Thành phố "):
        raise ValueError("Catalog thành phố không khớp Đà Nẵng mã 48")

    city["properties"] = {
        **city_meta,
        "sourceUrl": source_url,
    }
    for code, ward in wards.items():
        ward["properties"] = {
            **catalog[code],
            "cityCode": "48",
            "sourceName": ward["properties"]["ward_name"],
            "sourceUrl": source_url,
        }

    print(f"Đã đối chiếu {len(wards)} mã cấp xã và thành phố 48.")
    if args.validate_only:
        return

    output = args.output_dir.resolve()
    if output.exists():
        raise SystemExit(f"Đã có output: {output}. Chọn --output-dir mới.")

    output.parent.mkdir(parents=True, exist_ok=True)
    with TemporaryDirectory(prefix=".danang-", dir=output.parent) as tmp:
        stage = Path(tmp) / "snapshot"
        province_dir = stage / "48_da_nang"
        write_geojson(province_dir / "48_da_nang.geojson", [city])
        for code, ward in sorted(wards.items()):
            write_geojson(province_dir / "wards" / f"{code}.geojson", [ward])

        manifest = {
            "geometry_source_url": source_url,
            "metadata_catalog": CATALOG.relative_to(REPO).as_posix(),
            "extracted_at_utc": fetched_at,
            "source_sha256": hashlib.sha256(js.encode("utf-8")).hexdigest(),
            "city_count": 1,
            "ward_count": len(wards),
        }
        (stage / "manifest.json").write_text(
            json.dumps(manifest, ensure_ascii=False, indent=2), encoding="utf-8"
        )
        stage.rename(output)  # Chỉ công bố thư mục sau khi đã ghi đủ file.

    print(f"GeoJSON staging: {output}")


if __name__ == "__main__":
    main()