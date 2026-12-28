"""Trích thu nhập bình quân đầu người cấp xã Đà Nẵng năm 2026.

Mục đích: chuyển Phụ lục Quyết định 6019/QĐ-UBND ngày 23/12/2026
thành observations.json và manifest.json để Go importer nạp số liệu chính thức.

Input: PDF gốc và 94 GeoJSON mã địa giới cấp xã của Đà Nẵng sau sáp nhập.
Output: 93 quan sát, triệu đồng/người/năm, trong backend/data/danang-ward-income.

Luồng xử lý: kiểm tra danh tính văn bản, đọc bảng PDF theo dòng, chuẩn hóa tên
địa phương, đối chiếu mã địa giới, kiểm tra đủ 93 đơn vị và STT 1–93,
kiểm tra giá trị thập phân, ghi JSON và manifest kèm SHA-256.

Logic lõi: khớp chính xác tên đầy đủ sau chuẩn hóa Unicode và dấu thanh;
không khớp gần đúng, không ghép theo STT, không bổ sung giá trị Hoàng Sa.
PyMuPDF là dependency thứ ba (python -m pip install PyMuPDF); phần còn lại
(argparse, decimal, hashlib, json, pathlib, re, tempfile, unicodedata) là thư viện chuẩn.

Giới hạn: chỉ hỗ trợ biểu có STT, xã/phường, thu nhập năm 2026 của văn bản này;
PDF scan không có lớp text, tên trùng, bảng lỗi hoặc thiếu đơn vị sẽ dừng.
Không gọi mạng, không ghi DB. --validate-only không tạo tệp output.
"""

from __future__ import annotations

import argparse
import hashlib
import json
import re
import tempfile
import unicodedata
from collections import Counter
from datetime import datetime, timezone
from decimal import Decimal
from pathlib import Path

import pymupdf

ROOT = Path(__file__).resolve().parents[2]
DATA = ROOT / "backend" / "data"
DEFAULT_PDF = ROOT / "crawl" / "data" / "danang-economy" / "S7VqIN1798134013511_danang_ward_income.pdf"
DEFAULT_WARDS = DATA / "danang-boundary-staging" / "48_da_nang" / "wards"
DEFAULT_OUTPUT = DATA / "danang-ward-income"

SOURCE_DOCUMENT = "6019/QĐ-UBND"
SOURCE_DATE = "2026-12-23"
# Đây là trang thông báo chính thức, không giả định là URL tải PDF nguồn.
SOURCE_URL = "https://danang.gov.vn/web/dng/-/cong-bo-ket-qua-thu-nhap-binh-quan-dau-nguoi-nam-2026-cua-93-xa-phuong"
CITY_CODE = "48"
BOUNDARY_CODE = "vn_admin_2025_34"
HOANG_SA_CODE = "20333"
PERIOD_YEAR = 2026
INDICATOR_CODE = "income_per_capita_annual"
UNIT = "triệu đồng/người/năm"
ROW_COUNT = 93
ROW_PATTERN = re.compile(r"^\s*(\d+)\s+((?:Phường|Xã)\s+.+?)\s+(\d+,\d{3})\s*$", re.IGNORECASE)
ROW_START = re.compile(r"^\s*\d+\s+(?:Phường|Xã)\s+", re.IGNORECASE)


def normal_name(value: str) -> str:
    """Bỏ dấu thanh để khớp Hòa/Hoà, giữ khoảng trắng và loại hành chính."""
    value = unicodedata.normalize("NFD", value.casefold()).replace("đ", "d")
    value = "".join(character for character in value if not unicodedata.combining(character))
    return " ".join(value.split())


def load_ward_reference(folder: Path) -> dict[str, tuple[str, str]]:
    """Key là tên đầy đủ chuẩn hóa; fail closed khi mã hoặc tên trùng."""
    by_name: dict[str, tuple[str, str]] = {}
    all_codes: set[str] = set()
    count_types: Counter[str] = Counter()
    for path in sorted(folder.glob("*.geojson")):
        if not re.fullmatch(r"[0-9]{5}", path.stem):
            raise ValueError(f"Tên file địa giới không phải mã 5 chữ số: {path.name}")
        feature_collection = json.loads(path.read_text(encoding="utf-8-sig"))
        features = feature_collection.get("features", [])
        if feature_collection.get("type") != "FeatureCollection" or len(features) != 1:
            raise ValueError(f"Cần đúng một feature trong {path.name}")
        props = features[0]["properties"]
        code = props["code"]
        name = props["fullName"]
        if code != path.stem or code in all_codes or props["cityCode"] != CITY_CODE:
            raise ValueError(f"Mã/cấp tỉnh không hợp lệ hoặc trùng: {path.name}")
        all_codes.add(code)
        key = normal_name(name)
        if code == HOANG_SA_CODE:
            if key != "dac khu hoang sa":
                raise ValueError("Sai định danh mã đặc khu Hoàng Sa (20333)")
            continue
        kind = key.split(maxsplit=1)[0]
        if kind not in {"phuong", "xa"} or key in by_name:
            raise ValueError(f"Loại hành chính hoặc tên không hợp lệ/trùng: {name}")
        count_types[kind] += 1
        by_name[key] = (code, name)
    if len(all_codes) != 94 or HOANG_SA_CODE not in all_codes:
        raise ValueError(f"Cần đủ 94 mã địa giới, có Hoàng Sa; thấy {len(all_codes)}")
    if count_types != Counter({"phuong": 23, "xa": 70}):
        raise ValueError(f"Cơ cấu địa giới không khớp 23 phường + 70 xã: {count_types}")
    return by_name


def extract_observations(raw: bytes, wards: dict[str, tuple[str, str]]) -> list[dict]:
    rows: list[dict] = []
    seen_codes: set[str] = set()
    with pymupdf.open(stream=raw, filetype="pdf") as document:
        if len(document) < 3:
            raise ValueError("Thiếu Phụ lục trong văn bản PDF")
        first_page = document[0].get_text(sort=True)
        if not (
            re.search(r"6019\s*/\s*QĐ-UBND", first_page)
            and re.search(r"23\s+tháng\s+12\s+năm\s+2026", first_page)
            and "93 xã, phường" in first_page
            and "thu nhập bình quân đầu người" in first_page.casefold()
            and "số liệu thống kê chính thức" in first_page.casefold()
        ):
            raise ValueError("PDF không khớp QĐ 6019/QĐ-UBND ngày 23/12/2026")

        for page_number in range(3, len(document) + 1):
            page_text = document[page_number - 1].get_text(sort=True)
            # Chỉ nhận các trang có cột năm và đơn vị thu nhập đúng như Phụ lục.
            compact = re.sub(r"\s+", " ", page_text.casefold())
            if "năm 2026 (triệu đồng/người/năm)" not in compact or "stt" not in compact:
                raise ValueError(f"Trang {page_number} không có tiêu đề bảng mong đợi")
            page_rows = 0
            for line in page_text.splitlines():
                match = ROW_PATTERN.fullmatch(line)
                if match is None:
                    if ROW_START.match(line):
                        raise ValueError(f"Dòng bảng lỗi tại trang {page_number}: {line!r}")
                    continue
                raw_number, raw_name, raw_value = match.groups()
                number = int(raw_number)
                if number != len(rows) + 1:
                    raise ValueError(f"STT đứt đoạn/trùng tại trang {page_number}: {number}")
                key = normal_name(raw_name)
                if key not in wards:
                    raise ValueError(f"Không tìm thấy địa giới chính xác cho {raw_name!r}")
                code, _canonical_name = wards[key]
                if code in seen_codes:
                    raise ValueError(f"Trùng địa phương {raw_name} / {code}")
                value = Decimal(raw_value.replace(",", "."))
                if not value.is_finite() or value <= 0 or value.as_tuple().exponent != -3:
                    raise ValueError(f"Thu nhập không hợp lệ: {raw_name} = {raw_value}")
                rows.append({
                    "ward_code": code,
                    "ward_name": raw_name,
                    "indicator_code": INDICATOR_CODE,
                    "period_year": PERIOD_YEAR,
                    # JSON number; raw_value giữ nguyên cả các chữ số 0 sau dấu phẩy.
                    "value": float(value),
                    "unit": UNIT,
                    "source_document": SOURCE_DOCUMENT,
                    "source_page": page_number,
                    "row_number": number,
                    "source_value": raw_value,
                })
                seen_codes.add(code)
                page_rows += 1
            if page_rows == 0:
                raise ValueError(f"Không trích được dòng dữ liệu nào tại trang {page_number}")

    expected_codes = {code for code, _ in wards.values()}
    if len(rows) != ROW_COUNT or seen_codes != expected_codes:
        missing = sorted(expected_codes - seen_codes)
        extra = sorted(seen_codes - expected_codes)
        raise ValueError(f"Cần {ROW_COUNT} quan sát; thấy {len(rows)}; thiếu={missing}, thừa={extra}")
    return rows


def json_bytes(data: object) -> bytes:
    return (json.dumps(data, ensure_ascii=False, indent=2, allow_nan=False) + "\n").encode("utf-8")


def atomic_write(path: Path, content: bytes) -> None:
    """Không để JSON viết nửa chừng; manifest được ghi sau observations."""
    temporary = None
    try:
        with tempfile.NamedTemporaryFile(mode="wb", dir=path.parent, prefix=path.name + ".", suffix=".tmp", delete=False) as stream:
            temporary = Path(stream.name)
            stream.write(content)
        temporary.replace(path)
    finally:
        if temporary is not None and temporary.exists():
            temporary.unlink()


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--input", type=Path, default=DEFAULT_PDF)
    parser.add_argument("--wards-dir", type=Path, default=DEFAULT_WARDS)
    parser.add_argument("--output-dir", type=Path, default=DEFAULT_OUTPUT)
    parser.add_argument("--validate-only", action="store_true")
    args = parser.parse_args()

    raw = args.input.read_bytes()
    wards = load_ward_reference(args.wards_dir)
    rows = extract_observations(raw, wards)
    observations = json_bytes(rows)
    manifest = {
        "observations_file": "observations.json",
        "sha256": hashlib.sha256(observations).hexdigest(),
        "source_document": SOURCE_DOCUMENT,
        "source_date": SOURCE_DATE,
        "source_url": SOURCE_URL,
        "source_pdf": args.input.name,
        "source_sha256": hashlib.sha256(raw).hexdigest(),
        "city_code": CITY_CODE,
        "boundary_code": BOUNDARY_CODE,
        "period_year": PERIOD_YEAR,
        "indicator_code": INDICATOR_CODE,
        "unit": UNIT,
        "row_count": len(rows),
        "excluded_ward_code": HOANG_SA_CODE,
        "excluded_reason": "Không thuộc phạm vi công bố của QĐ 6019/QĐ-UBND",
        "status": "official_actual",
        "extracted_at_utc": datetime.now(timezone.utc).isoformat(),
    }
    low = min(rows, key=lambda row: row["value"])
    high = max(rows, key=lambda row: row["value"])
    print(f"Đã kiểm tra {len(rows)}/{ROW_COUNT} xã/phường (không gồm Hoàng Sa).")
    print(f"Thấp nhất: {low['ward_name']} = {low['source_value']}; cao nhất: {high['ward_name']} = {high['source_value']} {UNIT}")
    if args.validate_only:
        print("Chế độ validate-only: chưa ghi tệp.")
        return
    args.output_dir.mkdir(parents=True, exist_ok=True)
    atomic_write(args.output_dir / "observations.json", observations)
    atomic_write(args.output_dir / "manifest.json", json_bytes(manifest))
    print(f"Output: {args.output_dir}")


if __name__ == "__main__":
    main()
