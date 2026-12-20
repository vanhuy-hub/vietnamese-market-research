"""Trích dân số và mật độ cấp xã của Đà Nẵng từ JS công khai.

Đọc HTML để tìm bundle hoặc nhận bundle qua --js-file.
Đối chiếu mã với bộ địa giới của dự án rồi xuất JSON vào backend/data.
Không thực thi JavaScript. Ngày tải không phải kỳ thống kê.
"""

import argparse
import hashlib
import json
import re
import tempfile
from collections import Counter
from datetime import datetime, timezone
from html.parser import HTMLParser
from pathlib import Path
from urllib.parse import urljoin, urlsplit
from urllib.request import Request, urlopen


PAGE = "https://bando.danang.gov.vn/"
DATA = Path(__file__).resolve().parents[2] / "backend" / "data"
DEFAULT_WARDS = DATA / "danang-boundary-staging" / "48_da_nang" / "wards"
DEFAULT_OUT = DATA / "danang-population-staging"

# properties của lớp địa giới là object phẳng. Không đọc geometry.
STRING = r'"(?:[^"\\]|\\.)*"'
FEATURE = re.compile(
    r'type\s*:\s*"Feature"\s*,\s*properties\s*:\s*\{'
    r'((?:' + STRING + r'|[^{}"])*)\}\s*,\s*geometry\s*:'
)
PAIR = re.compile(
    r'\s*([A-Za-z_][A-Za-z_0-9]*)\s*:\s*('
    + STRING + r'|-?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?|null)'
    r'\s*(?:,|$)'
)


class Scripts(HTMLParser):
    def __init__(self):
        super().__init__()
        self.urls = []

    def handle_starttag(self, tag, attrs):
        attrs = dict(attrs)
        src = attrs.get("src")
        if tag == "script" and attrs.get("type") == "module" and src:
            url = urljoin(PAGE, src)
            if re.fullmatch(r"/assets/index-[\w-]+\.js", urlsplit(url).path):
                self.urls.append(url)


def download(url):
    request = Request(url, headers={"User-Agent": "DaNangPopulationExtractor/1.0"})
    with urlopen(request, timeout=30) as response:
        return response.read()


def parse_properties(text):
    result = {}
    position = 0
    while position < len(text):
        if not text[position:].strip():
            break
        match = PAIR.match(text, position)
        if not match:
            raise ValueError(f"Không đọc được properties gần: {text[position:position+60]!r}")
        key, value = match.groups()
        if key in result:
            raise ValueError(f"Trường bị lặp trong properties: {key}")
        result[key] = json.loads(value)
        position = match.end()
    return result


def extract(raw):
    rows = {}
    for match in FEATURE.finditer(raw.decode("utf-8-sig")):
        props = match[1]
        if not re.search(r"\bma_xa\s*:", props):
            continue
        p = parse_properties(props)
        if str(p["ma_tinh"]) != "48":
            continue

        raw_code = str(p["ma_xa"])
        if not re.fullmatch(r"[0-9]{1,5}", raw_code):
            raise ValueError(f"Mã xã không hợp lệ: {raw_code}")
        code = raw_code.zfill(5)
        if code in rows:
            raise ValueError(f"Trùng mã xã/phường: {code}")

        population = p["dan_so"]
        density = p["matdo_km2"]
        area = p["dtich_km2"]
        special_zero = code == "20333" and population == 0 and density == 0

        if type(population) is not int or (population <= 0 and not special_zero):
            raise ValueError(f"Dân số bất thường tại {code}: {population}")
        if type(density) not in (int, float) or not (
            0 < density < float("inf") or special_zero
        ):
            raise ValueError(f"Mật độ bất thường tại {code}: {density}")
        if type(area) not in (int, float) or not 0 < area < float("inf"):
            raise ValueError(f"Diện tích bất thường tại {code}: {area}")

        rows[code] = {
            "ward_code": code, "city_code": "48",
            "ward_name": p["ten_xa"], "ward_type": p["loai"],
            "population": None if special_zero else population,
            "population_raw": population,
            "density_people_per_km2": None if special_zero else density,
            "density_raw": density,
            "area_km2": area,
            "reference_date": None,
            "status": "zero_unverified" if special_zero else "as_reported",
        }
    return rows


def write_json(path, data):
    path.write_text(
        json.dumps(data, ensure_ascii=False, indent=2, allow_nan=False) + "\n",
        encoding="utf-8",
    )


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--js-file", type=Path, help="File JS đã tải sẵn")
    parser.add_argument("--wards-dir", type=Path, default=DEFAULT_WARDS)
    parser.add_argument("--output-dir", type=Path, default=DEFAULT_OUT)
    parser.add_argument("--validate-only", action="store_true")
    args = parser.parse_args()

    expected = {
        f.stem for f in args.wards_dir.glob("*.geojson")
        if re.fullmatch(r"[0-9]{5}", f.stem)
    }
    if len(expected) != 94:
        raise ValueError(f"Cần 94 file địa giới theo mã tại {args.wards_dir}; thấy {len(expected)}")

    bundle_url = None
    if args.js_file:
        raw = args.js_file.read_bytes()
    else:
        html = Scripts()
        html.feed(download(PAGE).decode("utf-8-sig"))
        urls = set(html.urls)
        if len(urls) != 1:
            raise ValueError(f"Cần đúng một bundle chính, tìm thấy {len(urls)}")
        bundle_url = urls.pop()
        if (urlsplit(bundle_url).scheme, urlsplit(bundle_url).hostname) != (
            "https", "bando.danang.gov.vn"
        ):
            raise ValueError("Bundle không nằm trên tên miền nguồn")
        raw = download(bundle_url)

    rows = extract(raw)
    missing, extra = expected - rows.keys(), rows.keys() - expected
    if missing or extra:
        raise ValueError(f"Thiếu mã: {sorted(missing)}; thừa mã: {sorted(extra)}")

    records = [rows[code] for code in sorted(rows)]
    qa = {
        "ward_count": len(records),
        "by_ward_type": dict(Counter(r["ward_type"] for r in records)),
        "unverified_zero_codes": [
            r["ward_code"] for r in records if r["status"] == "zero_unverified"
        ],
        "sum_of_source_rows_not_city_population": sum(
            r["population_raw"] for r in records
        ),
    }
    manifest = {
        "source_page": PAGE,
        "bundle_url": bundle_url,
        "local_js_file": args.js_file.name if args.js_file else None,
        "source_sha256": hashlib.sha256(raw).hexdigest(),
        "processed_at_utc": datetime.now(timezone.utc).isoformat(),
        "reference_date": None,
        "source_fields": ["ma_xa", "dan_so", "matdo_km2", "dtich_km2"],
    }

    print(json.dumps(qa, ensure_ascii=False, indent=2))
    if args.validate_only:
        return

    out = args.output_dir.resolve()
    if out.exists():
        raise FileExistsError(f"Không ghi đè thư mục đã có: {out}")
    out.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(dir=out.parent) as tmp:
        staged = Path(tmp) / "output"
        staged.mkdir()
        write_json(staged / "ward_population.json", records)
        write_json(staged / "qa_report.json", qa)
        write_json(staged / "manifest.json", manifest)
        staged.rename(out)
    print(f"Da xuat {len(records)} ban ghi vao {out}")


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, KeyError) as error:
        raise SystemExit(f"Lỗi: {error}")