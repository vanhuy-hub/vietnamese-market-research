"""Tra tọa độ doanh nghiệp công nghiệp hỗ trợ Đà Nẵng.

Input: Excel OOXML (dù có đuôi .xls).
Output: JSON và manifest trong backend/data/danang-enterprises-nominatim-staging; cache truy vấn giữ tại crawl/data/danang-enterprises-staging/cache.
Luồng: tách lô/số nhà, đường, KCN, truy vấn theo tên + địa chỉ → địa chỉ → đường → KCN, loại trùng.
gọi Nominatim tuần tự, lưu ứng viên, xuất dữ liệu để đối chiếu.
Thư viện: standard library và openpyxl (đọc Excel).
Giới hạn: ứng viên chưa phải vị trí xác minh; giữ nguyên mô tả nơi sản xuất,
không tự geocode. Public mode chỉ dùng cho danh sách nhỏ một lần,
không chạy định kỳ hoặc thu thập quy mô lớn. Xem
https://operations.osmfoundation.org/policies/nominatim/
"""

import argparse
import hashlib
import json
import math
import os
import re
import time
import unicodedata
from email.utils import parsedate_to_datetime
from datetime import datetime, timezone
from pathlib import Path
from urllib.error import HTTPError, URLError
from urllib.parse import urlencode, urlsplit
from urllib.request import Request, urlopen

from openpyxl import load_workbook

ROOT = Path(__file__).resolve().parents[2]
DATA = ROOT / "crawl" / "data"
BACKEND_DATA = ROOT / "backend" / "data"
DEFAULT_INPUT = DATA / "enterpries" / "doanh_nghiep_nong_nghiep_dich_vu-2026.xlsx"
DEFAULT_OUT = BACKEND_DATA / "danang-enterprises-nominatim-staging"
# Đường dẫn cache cũ độc lập với output mới: không mất checkpoint/quota.
CACHE_DIR = DATA / "danang-enterprises-staging" / "cache"
LEGACY_OUT = BACKEND_DATA / "danang-enterprises-staging"
PUBLIC_URL = "https://nominatim.openstreetmap.org/search"
POLICY = "https://operations.osmfoundation.org/policies/nominatim/"
PUBLIC_BUDGET = 1000
PUBLIC_INTERVAL = 16.0  # below four requests per minute
HEADERS = {
    0: "Phan loai",
    1: "Ten Doanh nghiep",
    2: "Nam bat dau SX",
    3: "Ma so thue",
    4: "Nganh SX KD chinh",
    5: "Ma nganh",
    6: "Dia chi VP",
    7: "Dia diem san xuat (ben ngoai tru so cong ty)",
    10: "Website",
    13: "Dien tich mat bang (m2)",
    14: "Tong so Lao dong (nguoi)",
}
FIELDS = {
    0: "industry_group", 1: "name", 2: "production_start_year",
    3: "tax_code", 4: "industry_description", 5: "industry_code",
    6: "office_address", 7: "production_site_raw", 10: "website",
    13: "site_area_raw", 14: "employees_raw",
}


def now():
    return datetime.now(timezone.utc).isoformat()


def clean(value):
    if value is None:
        return ""
    if isinstance(value, float) and value.is_integer():
        value = int(value)
    return " ".join(unicodedata.normalize("NFC", str(value)).split())


def folded(value):
    text = unicodedata.normalize("NFD", clean(value).casefold())
    return "".join(c for c in text if not unicodedata.combining(c)).replace("\u0111", "d")


def normalize_address(value):
    address = clean(value)
    if not address or folded(address) in {"-", "n/a", "khong", "chua co"}:
        return ""
    # Retain historic administrative names. Never invent a street or lot.
    address = re.sub(r"(?i)\bTP\s*\.\s*", "Th\u00e0nh ph\u1ed1 ", address)
    address = re.sub(r"(?i)\bQ\s*\.\s*", "Qu\u1eadn ", address)
    address = re.sub(r"(?i)\bP\s*\.\s*", "Ph\u01b0\u1eddng ", address)
    address = re.sub(r"(?i)\bKCN\b", "Khu c\u00f4ng nghi\u1ec7p", address)
    address = re.sub(r"(?i)(?:^|(?<=,))\s*\u0110N\s*$", " \u0110\u00e0 N\u1eb5ng", address)
    if "da nang" not in folded(address):
        address += ", \u0110\u00e0 N\u1eb5ng"
    if "viet nam" not in folded(address):
        address += ", Vi\u1ec7t Nam"
    return address



def split_address(query):
    """Tách địa chỉ có cấu trúc, không suy ra số nhà hay địa bàn còn thiếu."""
    text = re.sub(r"(?i)\s+(?=Khu công nghiệp\b)", ", ", query)
    text = re.sub(r"(?i)(Lô[^,]+?)\s+(?=đường\b)", r"\1, ", text)
    parts = [p.strip() for p in re.split(r",|\s+-\s+", text) if p.strip()]
    park = ""
    road = ""
    house = ""
    lot = ""
    locality = []
    for part in parts:
        key = folded(part)
        if key.startswith("khu cong nghiep ") and not park:
            park = part
        elif key.startswith("lo ") and not lot:
            lot = part
        elif key.startswith("duong ") and not road:
            road = part
        else:
            number = re.match(r"(?i)^(K?\d+[a-z]?(?:[/.-]\d+[a-z]?)*?)\s+(.+)$", part)
            if number and not road:
                house, road = number.groups()
            elif key not in {"viet nam", "da nang", "thanh pho da nang"}:
                locality.append(part)
    return {"house_number": house, "lot": lot, "street": road,
            "industrial_park": park, "locality": locality}


def query_plan(row):
    full = row["query"]
    if not full:
        return []
    parts = split_address(full)
    park, street = parts["industrial_park"], parts["street"]
    suffix = "Đà Nẵng, Việt Nam"
    queries = [("company_address", f'{row["name"]}, {full}'),
               ("full_address", full)]
    if street:
        context = [park] if park else parts["locality"][:2]
        queries.append(("street", ", ".join([street, *context, suffix])))
    if park:
        queries.append(("industrial_park", f"{park}, {suffix}"))
    seen = set()
    result = []
    for stage, query in queries:
        key = clean(query).casefold()
        if key not in seen:
            seen.add(key)
            result.append({"stage": stage, "query": query, "key": key})
    return result


def normalized_label(value):
    return " ".join(re.findall(r"[a-z0-9]+", folded(value)))


def street_label(value):
    label = normalized_label(value)
    label = re.sub(r"^duong ", "", label)
    return re.sub(r"\bso 0+(\d+)", r"so \1", label)


def park_label(value):
    return re.sub(r"^(khu cong nghiep|kcn) ", "", normalized_label(value))


def candidate_precision(row, candidate):
    """Chỉ xếp mức ứng viên dựa trên bằng chứng trả về, không theo mức query."""
    parts = split_address(row["query"])
    address = candidate.get("address")
    if not isinstance(address, dict):
        address = {}
    display = candidate.get("matched_address") or ""
    segments = [s.strip() for s in display.split(",")]
    labels = [*segments, *(str(v) for v in address.values() if isinstance(v, str))]
    city_ok = any(normalized_label(v) in {"da nang", "thanh pho da nang"} for v in labels)
    if not city_ok:
        return 0, "unconfirmed_locality"
    road = parts["street"]
    park = parts["industrial_park"]
    road_keys = ("road", "pedestrian", "residential", "footway", "cycleway")
    roads = [address.get(k, "") for k in road_keys]
    candidate_type = normalized_label(candidate.get("type"))
    category = normalized_label(candidate.get("category"))
    if category == "highway" and segments:
        roads.append(segments[0])
    road_ok = bool(road and any(street_label(v) == street_label(road) for v in roads if v))
    park_names = [v for v in labels if normalized_label(v).startswith(("khu cong nghiep ", "kcn "))]
    park_ok = bool(park and any(park_label(v) == park_label(park) for v in park_names))
    first = candidate.get("name") or (segments[0] if segments else "")
    name_ok = bool(row["name"] and normalized_label(first) == normalized_label(row["name"]))
    # A road midpoint or a park centroid must never be classified as a company.
    is_road = category == "highway" or candidate.get("address_type") == "road"
    is_park = category == "landuse" or candidate_type in {"industrial", "industrial area"}
    is_area = category in {"boundary", "place"} or candidate.get("address_type") in {
        "city", "suburb", "quarter", "county", "state", "municipality", "neighbourhood",
    }
    if name_ok and not (is_road or is_park or is_area):
        if (road_ok or park_ok) and (not park or park_ok):
            if not (road and any(roads) and not road_ok):
                return 3, "company_match_candidate"
    house = parts["house_number"]
    if house and not (is_road or is_park or is_area) and road_ok and (not park or park_ok):
        if normalized_label(address.get("house_number")) == normalized_label(house):
            return 3, "address_match_candidate"
    if road_ok and (not park or park_ok) and is_road:
        return 2, "street_approximate"
    if park_ok and is_park and park_label(first) == park_label(park):
        return 1, "industrial_park_approximate"
    return 0, "unconfirmed_match"


def evaluate(row, cache):
    """Kết quả đã cache + request tiếp theo, dừng khi mức thấp hơn không có ích."""
    plan = query_plan(row)
    history = []
    candidates = []
    for step in plan:
        entry = cache["entries"].get(step["key"])
        if entry is None:
            continue
        history.append({"stage": step["stage"], "query": step["query"],
                        "fetched_at": entry["fetched_at"], "candidate_count": len(entry["candidates"])})
        for candidate in entry["candidates"]:
            score, accuracy = candidate_precision(row, candidate)
            candidates.append({**candidate, "query_stage": step["stage"],
                               "precision_rank": score, "location_accuracy": accuracy})
    candidates.sort(key=lambda item: -item["precision_rank"])
    best = candidates[0]["precision_rank"] if candidates else 0
    next_step = None
    for step in plan:
        if best == 3:  # reuse a strong address match already in cache
            break
        if step["stage"] == "street" and best >= 2:
            continue
        if step["stage"] == "industrial_park" and best >= 1:
            continue
        if step["key"] not in cache["entries"]:
            next_step = step
            break
    strongest = [item for item in candidates if best and item["precision_rank"] == best]
    distinct = {(item["latitude"], item["longitude"]) for item in strongest}
    suggested = strongest[0] if len(distinct) == 1 else None
    if not plan:
        status = "missing_address"
    elif best:
        status = "needs_review"
    elif next_step:
        status = "pending"
    elif candidates:
        status = "unmatched"
    else:
        status = "not_found"
    return {
        "geocode_status": status,
        "search_complete": next_step is None,
        "next_stage": next_step["stage"] if next_step else None,
        "query_history": history,
        "address_parts": split_address(row["query"]),
        "latitude": None, "longitude": None,  # only after verification
        "suggested_latitude": suggested["latitude"] if suggested else None,
        "suggested_longitude": suggested["longitude"] if suggested else None,
        "location_accuracy": suggested["location_accuracy"] if suggested else None,
        "precision_class": ("potential_exact" if best == 3 else "approximate" if best else "unknown"),
        "geocoded_at": max((item["fetched_at"] for item in history), default=None),
        "candidates": candidates,
    }, next_step



def read_enterprises(path):
    rows = []
    # The source is actually an XLSX zip with an .xls suffix. A file
    # handle avoids openpyxl's extension check without renaming the input.
    with path.open("rb") as file:
        workbook = load_workbook(file, read_only=True, data_only=True)
        try:
            sheet = workbook.worksheets[0]
            iterator = sheet.iter_rows(values_only=True)
            header = next(iterator, ())
            for index, expected in HEADERS.items():
                if index >= len(header) or folded(header[index]) != expected.casefold():
                    raise ValueError(f"Unexpected workbook header at column {index + 1}")
            for row_number, cells in enumerate(iterator, 2):
                row = {
                    field: clean(cells[i]) if i < len(cells) else ""
                    for i, field in FIELDS.items()
                }
                if not row["name"]:
                    continue
                row["source_row"] = row_number
                row["query"] = normalize_address(row["office_address"])
                rows.append(row)
        finally:
            workbook.close()
    return rows


def load_cache(path):
    if not path.exists():
        return {"version": 1, "attempts": 0, "last_request_at": 0, "entries": {}}
    cache = json.loads(path.read_text(encoding="utf-8"))
    if cache.get("version") != 1 or not isinstance(cache.get("entries"), dict):
        raise ValueError("Invalid cache format; do not overwrite it")
    return cache


def replace_json_file(temp, path):
    """Thay file atomically, retry nếu Windows tạm khóa nguồn hoặc đích."""
    delays = (0.25, 0.5, 1.0, 2.0, 4.0, 8.0)
    for attempt in range(len(delays) + 1):
        try:
            temp.replace(path)
            return
        except PermissionError:
            if attempt == len(delays):
                # Không xóa hoặc ghi trực tiếp lên file đích khi replace lỗi.
                raise
            time.sleep(delays[attempt])


def write_json(path, value):
    """Ghi đầy đủ file tạm, sau đó commit; không gọi lại API khi retry."""
    temp = path.with_name(path.name + ".tmp")
    temp.write_text(json.dumps(value, ensure_ascii=False, indent=2, allow_nan=False), encoding="utf-8")
    replace_json_file(temp, path)


def retry_after_seconds(value):
    if value:
        try:
            return max(0, int(value))
        except ValueError:
            try:
                return max(0, parsedate_to_datetime(value).timestamp() - time.time())
            except (ValueError, TypeError, OverflowError):
                pass
    return 3600


def candidates_from_response(payload):
    if not isinstance(payload, list):
        raise ValueError("Nominatim response is not a list")
    result = []
    for item in payload:
        if not isinstance(item, dict):
            raise ValueError("Invalid candidate")
        lat, lon = float(item["lat"]), float(item["lon"])
        if not (math.isfinite(lat) and math.isfinite(lon) and -90 <= lat <= 90 and -180 <= lon <= 180):
            raise ValueError("Invalid candidate coordinates")
        result.append({
            "latitude": lat,
            "longitude": lon,
            "matched_address": item.get("display_name"),
            "name": item.get("name"),
            "category": item.get("category", item.get("class")),
            "type": item.get("type"),
            "address_type": item.get("addresstype"),
            "address": item.get("address"),
            "osm_type": item.get("osm_type"),
            "osm_id": item.get("osm_id"),
            "licence": item.get("licence"),
        })
    return result


def search(endpoint, query, contact):
    params = urlencode({
        "q": query, "format": "jsonv2", "countrycodes": "vn",
        "addressdetails": 1, "limit": 5,
    })
    # Only public company names and office addresses are transmitted, never tax codes or personal contacts.
    request = Request(endpoint + "?" + params, headers={
        "User-Agent": f"MarketResearchingWebsite-DaNangEnterprisePilot/1.0 ({contact})",
        "Accept": "application/json",
    })
    with urlopen(request, timeout=30) as response:
        raw = response.read(2_000_001)
        if len(raw) > 2_000_000:
            raise ValueError("Response too large")
        return candidates_from_response(json.loads(raw))


def pending_requests(rows, cache):
    for row in rows:
        while True:
            _, step = evaluate(row, cache)
            if step is None:
                break
            yield step
            if step["key"] not in cache["entries"]:
                raise RuntimeError("Request was not saved to cache")


def export(rows, cache, endpoint, out, source, stop_reason):
    result = []
    for row in rows:
        details, _ = evaluate(row, cache)
        result.append({**row, **details, "geocode_source": endpoint})
    write_json(out / "enterprises_geocoded.json", result)
    counts = {status: sum(r["geocode_status"] == status for r in result)
              for status in ["missing_address", "pending", "needs_review", "not_found", "unmatched"]}
    write_json(out / "manifest.json", {
        "source_file": source.name,
        "source_sha256": hashlib.sha256(source.read_bytes()).hexdigest(),
        "source_endpoint": endpoint,
        "attribution": "OpenStreetMap contributors (ODbL); " + POLICY,
        "generated_at": now(), "total_enterprises": len(rows),
        "unique_queries": len({r["query"].casefold() for r in rows if r["query"]}),
        "network_attempts_in_cache": cache["attempts"],
        "search_complete_count": sum(r["search_complete"] for r in result),
        "precision_counts": {kind: sum(r["precision_class"] == kind for r in result)
                             for kind in ["potential_exact", "approximate", "unknown"]},
        "counts": counts, "stop_reason": stop_reason,
    })
    print(counts)



def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--input", type=Path, default=DEFAULT_INPUT)
    parser.add_argument("--out", type=Path, default=DEFAULT_OUT)
    parser.add_argument("--endpoint", default=PUBLIC_URL)
    parser.add_argument("--contact", default=os.getenv("NOMINATIM_CONTACT", ""))
    parser.add_argument("--limit", type=int, default=10, help="Maximum new network attempts this run")
    parser.add_argument("--public-business-addresses", action="store_true",
                        help="Confirm this is a one-time small set of public business addresses")
    parser.add_argument("--dry-run", action="store_true", help="Read workbook and print counts; no network or writes")
    args = parser.parse_args()
    endpoint = args.endpoint.rstrip("/")
    parsed = urlsplit(endpoint)
    if parsed.scheme not in {"http", "https"} or not parsed.hostname or parsed.query or parsed.fragment:
        parser.error("Provide a complete /search endpoint without query parameters")
    public = parsed.hostname == "nominatim.openstreetmap.org"
    if public and endpoint != PUBLIC_URL:
        parser.error("Use the canonical HTTPS public endpoint")
    if args.limit < 1:
        parser.error("--limit must be positive")

    rows = read_enterprises(args.input)
    queries = {r["query"].casefold(): r["query"] for r in rows if r["query"]}
    print(f"Enterprises: {len(rows)}; distinct normalized office addresses: {len(queries)}")
    if args.dry_run:
        example = next((r for r in rows if r["source_row"] == 6 and r["query"]), None)
        if example is None:
            example = next((r for r in rows if r["query"]), None)
        if example:
            print(json.dumps({"address_parts": split_address(example["query"]),
                              "query_plan": query_plan(example)}, ensure_ascii=False, indent=2))
        return 0

    if not args.contact.strip() or "\n" in args.contact or "\r" in args.contact:
        parser.error("Set NOMINATIM_CONTACT or pass --contact with an application contact")
    # Deliberate adoption of the public API, not for private data or large jobs.
    if public and not args.public_business_addresses:
        parser.error("Read " + POLICY + " and confirm --public-business-addresses")
    if public and len(queries) > PUBLIC_BUDGET:
        parser.error("Dataset exceeds this small one-time public pilot; use a self-hosted endpoint")

    out = args.out.resolve()
    if out in {(DATA / "danang-enterprises-vietmap-staging").resolve(),
               (BACKEND_DATA / "danang-enterprises-vietmap-staging").resolve()}:
        parser.error("Không ghi đè staging của VIETMAP.")
    if out == LEGACY_OUT.resolve():
        # Legacy backend staging lưu workbook công nghiệp hỗ trợ trước đó.
        # Chỉ cho dùng lại khi người dùng truyền đúng nguồn cũ, không ghi đè bộ 149 hồ sơ.
        legacy_manifest = out / "manifest.json"
        if not legacy_manifest.is_file():
            parser.error("Thư mục legacy cần manifest xác nhận nguồn; chọn --out riêng.")
        try:
            existing = json.loads(legacy_manifest.read_text(encoding="utf-8"))
        except (OSError, ValueError):
            parser.error("Không đọc được manifest legacy; chọn --out riêng.")
        if existing.get("source_file") != args.input.name:
            parser.error("Nguồn legacy khác workbook hiện tại; chọn --out riêng.")
    args.out.mkdir(parents=True, exist_ok=True)
    # Use one cache and one lock across all runs on this project/machine.
    # Never run simultaneous workers or create fresh caches to circumvent limits.
    cache_dir = CACHE_DIR
    cache_dir.mkdir(parents=True, exist_ok=True)
    cache_path = cache_dir / (hashlib.sha256(endpoint.encode()).hexdigest()[:16] + ".json")
    lock_path = cache_path.with_suffix(".lock")
    try:
        with lock_path.open("x", encoding="utf-8") as lock:
            lock.write(str(os.getpid()))
    except FileExistsError:
        parser.error(f"Another run may be active: {lock_path}. Check before removing a stale lock.")

    reason = "completed"
    attempts = 0
    try:
        cache = load_cache(cache_path)
        try:
            for step in pending_requests(rows, cache):
                key, query = step["key"], step["query"]
                if time.time() < cache.get("retry_not_before", 0):
                    reason = "server_cooldown"
                    print("Server cooldown is still active; resume later.")
                    break
                if attempts >= args.limit:
                    reason = "run_limit"
                    break
                if public and cache["attempts"] >= PUBLIC_BUDGET:
                    reason = "public_pilot_budget"
                    break
                interval = PUBLIC_INTERVAL if public else 1.1
                time.sleep(max(0, interval - (time.time() - cache["last_request_at"])))
                # Persist the rate limit and count even if the HTTP request fails.
                cache["attempts"] += 1
                cache["last_request_at"] = time.time()
                write_json(cache_path, cache)
                attempts += 1
                try:
                    candidates = search(endpoint, query, args.contact)
                except HTTPError as exc:
                    reason = f"http_{exc.code}"
                    if exc.code in {403, 429, 503}:
                        delay = retry_after_seconds(exc.headers.get("Retry-After"))
                        if exc.code == 403:
                            delay = max(delay, 86400)
                        cache["retry_not_before"] = time.time() + delay
                        write_json(cache_path, cache)
                    print(f"Stopped: HTTP {exc.code}; Retry-After={exc.headers.get('Retry-After')}. Resume later; no immediate retries.")
                    break
                except (URLError, TimeoutError, ValueError, KeyError, TypeError) as exc:
                    reason = "request_error"
                    print(f"Stopped: {type(exc).__name__}. Resume later.")
                    break
                cache["entries"][key] = {"fetched_at": now(), "candidates": candidates}
                write_json(cache_path, cache)
                print(f"[{attempts}/{args.limit}] {step['stage']}: {len(candidates)} candidates")
        except KeyboardInterrupt:
            reason = "interrupted"
        finally:
            export(rows, cache, endpoint, args.out, args.input, reason)
    finally:
        lock_path.unlink()
    return 0 if reason in {"completed", "run_limit"} else 1


if __name__ == "__main__":
    raise SystemExit(main())
