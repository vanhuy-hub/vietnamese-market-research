"""Xuất các điểm công cộng từ bản đồ Đà Nẵng sang GeoJSON staging.

Input: JS nhúng của bando.danang.gov.vn hoặc tệp local --js-file.
Output: public_pois.geojson, unmatched_pois.json, manifest.json.
Luồng: tìm bundle → nhận diện từng mảng theo schema → chuẩn hóa điểm → xuất.
Chỉ đọc literal, không thực thi JavaScript; thư viện chuẩn Python.
Kiểm tra tọa độ sơ bộ, không xác minh ngoài thực địa, không import database.
"""

from __future__ import annotations

import argparse
from collections import Counter
from datetime import datetime, timezone
import hashlib
from html.parser import HTMLParser
import json
from pathlib import Path
import re
from tempfile import TemporaryDirectory
from urllib.error import URLError
from urllib.parse import urljoin, urlsplit
from urllib.request import urlopen
import time

HOME = "https://bando.danang.gov.vn/"
HOST = urlsplit(HOME).hostname
DEFAULT_OUT = Path(__file__).resolve().parents[2] / "backend/data/danang-poi-staging"
DECODER = json.JSONDecoder()
KEY_TOKEN = re.compile(r'"(?:\\.|[^"\\])*"|(?P<key>[A-Za-z_$][\w$]*)(?=\s*:)')
JSON_PARSE = re.compile(r"JSON\.parse\(\s*('(?:\\.|[^'\\])*')\s*\)")


class BundleFinder(HTMLParser):
    def __init__(self):
        super().__init__()
        self.urls = set()

    def handle_starttag(self, tag, attrs):
        attrs = dict(attrs)
        src = attrs.get("src") or ""
        if tag == "script" and attrs.get("type") == "module" and re.fullmatch(
            r"/assets/index-[A-Za-z0-9_-]+\.js", src
        ):
            self.urls.add(urljoin(HOME, src))


def fetch(url):
    for attempt in range(2):
        try:
            with urlopen(url, timeout=25) as response:
                final = urlsplit(response.geturl())
                if final.scheme != "https" or final.hostname != HOST:
                    raise ValueError("Nguồn chuyển hướng ra ngoài tên miền bản đồ")
                data = response.read(20_000_001)
                if len(data) > 20_000_000:
                    raise ValueError("Tệp JS vượt giới hạn 20 MB")
                return data
        except (URLError, TimeoutError) as exc:
            if attempt or (
                getattr(exc, "code", None) not in (None, 429, 502, 503, 504)
            ):
                raise
            time.sleep(2)
    raise AssertionError("fetch did not return")


def load_source(local_file):
    if local_file:
        return local_file.read_bytes(), None
    finder = BundleFinder()
    finder.feed(fetch(HOME).decode("utf-8-sig"))
    if len(finder.urls) != 1:
        raise ValueError("Không xác định được đúng một bundle JS chính")
    url = next(iter(finder.urls))
    return fetch(url), url


def fix_keys(content):
    return KEY_TOKEN.sub(
        lambda match: json.dumps(match["key"]) if match["key"] else match[0],
        content,
    )


def read_quoted_arrays(js):
    # Bundle hiện dùng chuỗi JS nháy đơn chứa JSON.
    for match in JSON_PARSE.finditer(js):
        payload = match[1][1:-1]
        if not payload.lstrip().startswith("["):
            continue
        # Giải mã lớp escape ngoài của chuỗi JS mà không chạy biểu thức.
        pieces = []
        i = 0
        while i < len(payload):
            char = payload[i]
            if char == "\\":
                i += 1
                escaped = payload[i]
                simple = {"n": "\n", "r": "\r", "t": "\t", "b": "\b", "f": "\f",
                          "v": "\v", "\\": "\\", "'": "'", '"': '"', "/": "/"}
                if escaped in simple:
                    char = simple[escaped]
                elif escaped in ("u", "x"):
                    size = 4 if escaped == "u" else 2
                    char = chr(int(payload[i + 1:i + 1 + size], 16))
                    i += size
                else:
                    raise ValueError("Escape JS chưa được hỗ trợ")
            pieces.append(char)
            i += 1
        arr = json.loads("".join(pieces))
        if isinstance(arr, list) and arr and isinstance(arr[0], dict):
            yield arr


QUOTED_SCHEMAS = {
    "office": {"new_commune_ward", "locations", "merged_communes_wards"},
    "police": {"name", "bases", "cic_address", "cic_location"},
    "school": {"phan_loai", "ten", "dia_chi", "vi_do", "kinh_do"},
    "health": {"loai_co_so_y_te", "ten_don_vi", "dia_chi", "vi_do", "kinh_do"},
    "aed": {"so_thu_tu_may_aed", "vi_tri_dang_dat_may_aed", "vi_do", "kinh_do"},
}
LITERAL_SCHEMAS = {
    "department": ("id", {"id", "name", "floor", "location"}),
    "tax": ("ten_don_vi", {"ten_don_vi", "dia_ban_quan_ly", "vi_do", "kinh_do"}),
    "social_insurance": ("ten_don_vi", {"ten_don_vi", "dia_ban", "vi_do", "kinh_do"}),
    "starlink": ("phan_loai", {"dia_diem_lap_dat", "ngay_lap_dat_nghiem_thu", "vi_do", "kinh_do"}),
}


def read_literal_layers(js):
    # Chỉ xét array object bắt đầu bằng những field đã biết, không chạy JS.
    first_keys = "|".join(sorted({k for k, _ in LITERAL_SCHEMAS.values()}))
    prefix = re.compile(
        r"=\s*(?P<array>\[\s*\{\s*(?P<key>" + first_keys + r")\s*:)"
    )
    for m in prefix.finditer(js):
        # Tất cả mảng literal đã xác minh đều nhỏ hơn 512 KiB.
        sample = fix_keys(js[m.start("array"):m.start("array") + 524_288])
        for group, (key, fields) in LITERAL_SCHEMAS.items():
            if m["key"] != key:
                continue
            first, _ = DECODER.raw_decode(sample, sample.index("{"))
            if not isinstance(first, dict) or not fields <= first.keys():
                continue
            rows, _ = DECODER.raw_decode(sample)
            yield group, rows


def collect_layers(js):
    layers = {}

    def register(group, rows):
        if group in layers:
            raise ValueError(f"Tìm thấy nhiều mảng cho lớp {group}")
        layers[group] = rows

    for rows in read_quoted_arrays(js):
        for group, keys in QUOTED_SCHEMAS.items():
            if keys <= rows[0].keys():
                register(group, rows)
    for group, rows in read_literal_layers(js):
        register(group, rows)
    missing = (QUOTED_SCHEMAS.keys() | LITERAL_SCHEMAS.keys()) - layers.keys()
    if missing:
        raise ValueError(f"Thiếu lớp, cấu trúc JS có thể đã đổi: {sorted(missing)}")
    return layers


def clean(value):
    return " ".join(value.split()) if isinstance(value, str) else ""


def position(lng, lat):
    try:
        if isinstance(lng, bool) or isinstance(lat, bool):
            return None
        x, y = (float(str(v).strip().replace(",", ".")) for v in (lng, lat))
    except (TypeError, ValueError):
        return None
    # Loại giá trị rỗng, (0,0), NaN và tọa độ rõ ràng không hợp lý.
    # Đây không phải phép đối chiếu polygon Đà Nẵng.
    return [x, y] if 100 < x < 120 and 8 < y < 24 else None


def nested_pos(obj):
    obj = obj or {}
    return position(obj.get("lng"), obj.get("lat"))


def row(kind, name, address, coords, *, subtype="", source_area="", served_area="",
        source_ref="", review=None, **extra):
    return {
        "category": kind,
        "subtype": clean(subtype),
        "name": clean(name),
        "address": clean(address),
        "source_area": clean(source_area),
        "served_area": clean(served_area),
        "source_ref": source_ref,
        "coords": coords,
        "review": review,
        **extra,
    }


def flatten_layers(layers):
    office_types = {
        "ubnd": "Trụ sở UBND",
        "ttpvhcc": "Trung tâm Phục vụ hành chính công",
        "both": "Trụ sở UBND và trung tâm hành chính công",
    }
    for i, group in enumerate(layers["office"], 1):
        area = clean(group["new_commune_ward"])
        locations = group.get("locations") or []
        for j, x in enumerate(locations, 1):
            role = clean(x.get("type")) or "both"
            label = office_types.get(role, role)
            yield row("office", clean(x.get("name")) or f"{label} {area}", x.get("address"),
                      position(x.get("longitude"), x.get("latitude")), subtype=role,
                      served_area=area, source_ref=f"office:{i}:{j}",
                      review="verify_hoang_sa_office" if "Hoàng Sa" in area else None)
    for i, group in enumerate(layers["police"], 1):
        area = clean(group["name"])
        for j, x in enumerate(group.get("bases") or [], 1):
            yield row("police", f"Công an {area}", x.get("address"),
                      nested_pos(x.get("location")), served_area=area,
                      source_ref=f"police:{i}:{j}",
                      is_main_station=(j == 1),
                      offers_id_service=(j == 1 and group.get("is_same") is True))
        if group.get("cic_address") or group.get("cic_location"):
            if group.get("is_same") is not True:
                yield row("identity_service", f"Điểm làm căn cước {area}",
                          group.get("cic_address"), nested_pos(group.get("cic_location")),
                          served_area=area, source_ref=f"identity_service:{i}")
    for i, x in enumerate(layers["department"], 1):
        loc = x.get("location") or {}
        yield row("department", x.get("name"), loc.get("address"), nested_pos(loc),
                  subtype="Sở, ban, ngành", source_ref=f"department:{i}",
                  floor=clean(x.get("floor")))
    for kind in ("tax", "social_insurance", "starlink", "school", "health", "aed"):
        for i, x in enumerate(layers[kind], 1):
            name_field, address_field, subtype_field = {
                "tax": ("ten_don_vi", "dia_chi", None),
                "social_insurance": ("ten_don_vi", "dia_chi", None),
                "starlink": ("dia_diem_lap_dat", "dia_chi", "phan_loai"),
                "school": ("ten", "dia_chi", "phan_loai"),
                "health": ("ten_don_vi", "dia_chi", "loai_co_so_y_te"),
                "aed": ("vi_tri_dang_dat_may_aed", None, None),
            }[kind]
            yield row(
                kind, x.get(name_field), x.get(address_field),
                position(x.get("kinh_do"), x.get("vi_do")),
                subtype=x.get(subtype_field), source_area=x.get("phuong_xa") or x.get("phuong"),
                served_area=x.get("dia_ban_quan_ly") or x.get("dia_ban"),
                source_ref=f"{kind}:{i}",
            )


def build_outputs(layers):
    features, unmatched = [], []
    counts = Counter()
    candidate_duplicates = Counter()
    for props in flatten_layers(layers):
        category = props["category"]
        counts[(category, "source_rows")] += 1
        coords = props.pop("coords")
        reason = props.pop("review") or (
            "invalid_coordinates" if coords is None else "missing_name" if not props["name"] else None
        )
        if reason:
            unmatched.append({**props, "reason": reason, "source_coordinates": coords})
            counts[(category, "pending_review")] += 1
            continue
        key = (category, props["name"].casefold(), props["address"].casefold(),
               round(coords[0], 6), round(coords[1], 6))
        candidate_duplicates[key] += 1
        counts[(category, "points")] += 1
        features.append({
            "type": "Feature",
            "properties": props,
            "geometry": {"type": "Point", "coordinates": coords},
        })
    totals = {group: {status: counts[(group, status)] for status in
                      ("source_rows", "points", "pending_review")}
              for group in sorted({group for group, _ in counts})}
    duplicates = sum(n - 1 for n in candidate_duplicates.values() if n > 1)
    return features, unmatched, totals, duplicates


def write_json(path, value):
    path.write_text(json.dumps(value, ensure_ascii=False, allow_nan=False),
                    encoding="utf-8")


def main():
    parser = argparse.ArgumentParser(description="Xuất dữ liệu điểm công cộng Đà Nẵng.")
    parser.add_argument("--js-file", type=Path, help="Dùng bundle đã tải thay vì truy cập mạng")
    parser.add_argument("--output-dir", type=Path, default=DEFAULT_OUT)
    parser.add_argument("--validate-only", action="store_true")
    args = parser.parse_args()
    output = args.output_dir.resolve()
    if output.exists() and not args.validate_only:
        parser.error(f"Output đã tồn tại: {output}. Chọn --output-dir mới.")
    raw, url = load_source(args.js_file)
    layers = collect_layers(raw.decode("utf-8-sig"))
    points, pending, counts, duplicates = build_outputs(layers)
    manifest = {
        "source_page": HOME,
        "source_bundle_url": url,
        "source_mode": "local_file" if args.js_file else "live",
        "source_sha256": hashlib.sha256(raw).hexdigest(),
        "extracted_at_utc": datetime.now(timezone.utc).isoformat(),
        "coordinate_order": "longitude, latitude",
        "reuse_rights": "unverified",
        "counts": counts,
        "poi_count": len(points),
        "pending_review_count": len(pending),
        "duplicate_candidates_not_removed": duplicates,
    }
    print(json.dumps(manifest, ensure_ascii=False, indent=2))
    if args.validate_only:
        return

    output.parent.mkdir(parents=True, exist_ok=True)
    with TemporaryDirectory(prefix=".danang-poi-", dir=output.parent) as tmp:
        stage = Path(tmp) / "snapshot"
        stage.mkdir()
        write_json(stage / "public_pois.geojson", {"type": "FeatureCollection", "features": points})
        write_json(stage / "unmatched_pois.json", pending)
        write_json(stage / "manifest.json", manifest)
        stage.rename(output)
    print(f"Đã xuất dữ liệu staging: {output}")


if __name__ == "__main__":
    main()
