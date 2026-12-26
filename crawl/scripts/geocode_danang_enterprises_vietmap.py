"""Geocode văn phòng doanh nghiệp Đà Nẵng bằng VIETMAP v4.

Input Excel như pipeline Nominatim; output JSON staging, manifest và QA tại
backend/data/danang-enterprises-vietmap-staging. Checkpoint cache vẫn ở crawl/data.
Luồng: tên + địa chỉ -> autocomplete -> place detail -> đối chiếu; nếu chưa đủ
bằng chứng, search địa chỉ đầy đủ. Không lấy tâm đường/KCN làm điểm công ty.
Cache theo query/refid, ghi ngay từng response; không giới hạn số request
mặc định, thống kê chung theo ngày ICT và khóa một tiến trình.
Không phân cache theo key; quota thực tế kiểm tra trên VIETMAP Console.
Không tự ghi vào PostgreSQL.
Thư viện chuẩn + openpyxl (qua reader hiện có). Tọa độ chỉ là ứng viên,
không phải vị trí xác minh. Chỉ lưu khi điều khoản tài khoản cho phép.
"""
import argparse
from collections import Counter, defaultdict
from datetime import datetime, timedelta, timezone
import hashlib
import json
import os
from pathlib import Path
import sys
import time

from geocode_danang_enterprises import (
    DATA, DEFAULT_INPUT, clean, normalized_label, now, read_enterprises, replace_json_file, write_json,
)
from vietmap_v4_client import VietmapV4Client, VietmapRequestError, VietmapStopError
from vietmap_match import evaluate

ROOT = Path(__file__).resolve().parents[2]
OUT = ROOT / "backend" / "data" / "danang-enterprises-vietmap-staging"
# Giữ nguyên đường dẫn checkpoint hiện tại, không phát sinh truy vấn lại.
CACHE = DATA / "danang-enterprises-vietmap-staging" / "cache" / "vietmap-v4.json"
SOURCE = "https://maps.vietmap.vn/api/search/v4"
DOCS = "https://maps.vietmap.vn/docs/map-api/geocode-version/geocode-v4/"
FOCUS = "16.05,108.20"
ICT = timezone(timedelta(hours=7))
DETAIL_LIMIT = 3


def load_key(env_file):
    """Ưu tiên process env, rồi .env được chỉ định; không in nội dung key."""
    key = os.getenv("VIETMAP_API_KEY", "").strip()
    if key:
        return key
    if not env_file.is_file():
        return ""
    for line in env_file.read_text(encoding="utf-8-sig").splitlines():
        name, sep, value = line.strip().partition("=")
        if sep and name.strip().removeprefix("export ") == "VIETMAP_API_KEY":
            value = value.strip()
            if value.startswith(("'", '"')):
                quote = value[0]
                end = value.find(quote, 1)
                return value[1:end].strip() if end > 0 else ""
            return value.split(" #", 1)[0].strip()
    return ""


def steps(row):
    if not row["query"]:
        return []
    return [("company_address", f'{row["name"]}, {row["query"]}'),
            ("full_address", row["query"])]


def entry_key(stage, query):
    return hashlib.sha256(("v4|" + stage + "|focus=" + FOCUS + "|" + clean(query)).encode("utf-8")).hexdigest()


def read_cache_file(path):
    value = json.loads(path.read_text(encoding="utf-8"))
    if not isinstance(value, dict) or value.get("version") != 1 or not all(
            isinstance(value.get(k), dict) for k in ("search", "place", "daily")):
        raise ValueError("Cache sai định dạng, không tự ghi đè.")
    if not isinstance(value.get("last_request_at"), (int, float)):
        raise ValueError("Cache thiếu thời điểm request.")
    if any(not isinstance(bucket, dict) or any(
            type(count) is not int or count < 0 for count in bucket.values())
            for bucket in value["daily"].values()):
        raise ValueError("Cache có thống kê request không hợp lệ.")
    return value


def cache_extends(old, new):
    """Chỉ phục hồi checkpoint giữ nguyên kết quả cũ và bộ đếm không giảm."""
    return (
        new["last_request_at"] >= old["last_request_at"]
        and all(k in new[section] and new[section][k] == v
                for section in ("search", "place") for k, v in old[section].items())
        and all(new["daily"].get(day, {}).get(endpoint, -1) >= count
                for day, bucket in old["daily"].items() for endpoint, count in bucket.items())
    )


def load_cache():
    """Đọc cache và khôi phục file tạm hợp lệ sau lỗi atomic replace (đã có lock)."""
    empty = {"version": 1, "search": {}, "place": {}, "daily": {}, "last_request_at": 0}
    value = read_cache_file(CACHE) if CACHE.exists() else empty
    temp = CACHE.with_name(CACHE.name + ".tmp")
    if not temp.exists():
        return value
    try:
        pending = read_cache_file(temp)
    except (ValueError, UnicodeError):
        if not CACHE.exists():
            raise ValueError("Cache tạm không hợp lệ và không có cache chính; cần kiểm tra trước khi chạy lại.")
        print("Bỏ qua checkpoint tạm chưa ghi hoàn chỉnh; giữ cache chính.", file=sys.stderr)
        return value
    if not cache_extends(value, pending):
        raise ValueError("Cache tạm không phải bản tiếp nối cache chính; giữ cả hai file để kiểm tra.")
    replace_json_file(temp, CACHE)
    print("Đã khôi phục checkpoint VIETMAP từ file .tmp.")
    return pending


class DailyRequestStats:
    """Thống kê chung cả request lỗi, không dùng làm giới hạn giữa các lần chạy."""
    def __init__(self, cache):
        self.cache = cache

    def __call__(self, endpoint):
        # Giữ khoảng cách kể cả khi chạy lại script; client xử lý lỗi quota từ nhà cung cấp.
        time.sleep(max(0, 1.0 - (time.time() - self.cache.get("last_request_at", 0))))
        day = datetime.now(ICT).date().isoformat()
        bucket = self.cache["daily"].setdefault(day, {})
        bucket[endpoint] = bucket.get(endpoint, 0) + 1
        self.cache["last_request_at"] = time.time()
        # Ghi trước khi gửi để không mất thống kê nếu chương trình bị gián đoạn.
        write_json(CACHE, self.cache)


def lookup_row(row, cache, client=None):
    """client=None chỉ đọc cache; trả kết quả và cờ cần request mới."""
    candidates, history = [], []
    complete = True
    for stage, query in steps(row):
        key = entry_key(stage, query)
        entry = cache["search"].get(key)
        if entry is None:
            if client is None:
                complete = False
                break
            result_list = (client.autocomplete(query, focus=FOCUS, layers="POI")
                           if stage == "company_address" else client.search(query, focus=FOCUS))
            entry = {"fetched_at": now(), "candidates": result_list}
            cache["search"][key] = entry
            write_json(CACHE, cache)
        history.append({"stage": stage, "query": query, "fetched_at": entry["fetched_at"],
                        "candidate_count": len(entry["candidates"])})
        # Lấy tối đa 3 kết quả khác nhau theo thứ tự provider.
        refs = list(dict.fromkeys(str(c["refid"]) for c in entry["candidates"] if c.get("refid")))[:DETAIL_LIMIT]
        for ref in refs:
            detail = cache["place"].get(ref)
            if detail is None:
                if client is None:
                    complete = False
                    continue
                detail = {"fetched_at": now(), "candidate": client.detail(ref)}
                cache["place"][ref] = detail
                write_json(CACHE, cache)
            if detail["candidate"]:
                candidates.append({**detail["candidate"], "refid": ref,
                                   "query_stage": stage, "fetched_at": detail["fetched_at"]})
        if not complete:
            break
        result = evaluate(row, candidates)
        if any(c.get("precision_rank") == 3 for c in result["candidates"]):
            break
    result = evaluate(row, candidates)
    result["query_history"] = history
    result["search_complete"] = complete
    result["next_stage"] = None if complete else stage
    if not complete:
        # Partial results are not ready for import, even if one candidate looks good.
        result.update(geocode_status="pending", suggested_latitude=None,
                      suggested_longitude=None, location_accuracy=None)
    result["geocoded_at"] = max((c["fetched_at"] for c in candidates),
                                default=max((h["fetched_at"] for h in history), default=None))
    return {**row, **result, "geocode_source": SOURCE}, complete


def flag_collisions(rows):
    """Giữ điểm đồng địa chỉ thật; chặn cùng điểm/refid nhưng khác địa chỉ."""
    groups = defaultdict(list)
    identities = defaultdict(list)
    for row in rows:
        if row.get("geocode_status") != "needs_review":
            continue
        tax = clean(row.get("tax_code"))
        identity = ("tax", tax) if tax else ("name_address", clean(row["name"]).casefold(),
                                             clean(row["office_address"]).casefold())
        identities[identity].append(row)
        if row.get("suggested_latitude") is None or row.get("suggested_longitude") is None:
            continue
        coords = (row["suggested_latitude"], row["suggested_longitude"])
        # Exact coordinate only; never snap points together or add jitter.
        groups[("coordinate", coords)].append(row)
        for c in row["candidates"]:
            if c.get("precision_rank") == 3 and c.get("refid"):
                groups[("refid", c["refid"])].append(row)

    conflicts = set()
    report = []
    for (kind, _), members in groups.items():
        distinct = {r["source_row"]: r for r in members}
        if len(distinct) < 2:
            continue
        addresses = {clean(r["office_address"]).casefold() for r in distinct.values()}
        conflict = len(addresses) > 1 or kind == "refid" and len({
            normalized_label(r["name"]) for r in distinct.values()}) > 1
        report.append({"kind": kind, "source_rows": sorted(distinct), "conflict": conflict})
        if conflict:
            conflicts.update(distinct)
    duplicate_rows = {r["source_row"] for members in identities.values() if len(members) > 1 for r in members}
    for row in rows:
        reasons = []
        if row["source_row"] in conflicts:
            reasons.append("shared_candidate_conflict")
        if row["source_row"] in duplicate_rows:
            reasons.append("duplicate_enterprise_identity")
        if reasons:
            row.update(geocode_status="unmatched", suggested_latitude=None,
                       suggested_longitude=None, location_accuracy=None,
                       precision_class="unknown", review_reasons=reasons)
    return {"shared_groups": report, "conflicting_rows": sorted(conflicts),
            "duplicate_identity_rows": sorted(duplicate_rows)}


def export(rows, cache, out, source, reason):
    records = [lookup_row(row, cache)[0] for row in rows]
    qa = flag_collisions(records)
    counts = dict(Counter(r["geocode_status"] for r in records))
    points = {(r["suggested_latitude"], r["suggested_longitude"]) for r in records
              if r.get("suggested_latitude") is not None and r.get("suggested_longitude") is not None}
    qa.update(suggested_count=sum(r.get("suggested_latitude") is not None for r in records),
              distinct_points=len(points), verified_count=0)
    write_json(out / "enterprises_geocoded.json", records)
    write_json(out / "qa_report.json", qa)
    write_json(out / "manifest.json", {
        "source_file": source.name,
        "source_sha256": hashlib.sha256(source.read_bytes()).hexdigest(),
        "source_endpoint": SOURCE, "source_provider": "VIETMAP v4", "autocomplete_endpoint": "https://maps.vietmap.vn/api/autocomplete/v4", "place_endpoint": "https://maps.vietmap.vn/api/place/v4",
        "attribution": "VIETMAP", "documentation": DOCS,
        "generated_at": now(), "total_enterprises": len(rows),
        "counts": counts, "stop_reason": reason,
        "daily_requests": cache["daily"], "search_complete_count": sum(r["search_complete"] for r in records),
        "verified_count": 0,
    })
    print(counts)
    print(f"Suggested: {qa['suggested_count']}; distinct points: {len(points)}; verified: 0")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--input", type=Path, default=DEFAULT_INPUT)
    parser.add_argument("--out", type=Path, default=OUT)
    parser.add_argument("--env-file", type=Path, default=ROOT / "crawl" / ".env")
    parser.add_argument("--limit", type=int, default=10, help="Số hồ sơ chưa xong tối đa mỗi lần chạy")
    parser.add_argument("--max-search", type=int, default=None, help="Tùy chọn giới hạn thủ công Search/Autocomplete; mặc định không giới hạn request")
    parser.add_argument("--max-place", type=int, default=None, help="Tùy chọn giới hạn thủ công Place; mặc định không giới hạn request")
    parser.add_argument("--dry-run", action="store_true")
    parser.add_argument("--allow-storage", action="store_true",
                        help="Xác nhận gói VIETMAP cho phép lưu/cache kết quả phục vụ dự án")
    args = parser.parse_args()
    if args.limit < 1 or any(limit is not None and limit < 1
                           for limit in (args.max_search, args.max_place)):
        parser.error("Nếu truyền giới hạn thủ công, giá trị phải là số nguyên dương.")
    rows = read_enterprises(args.input)
    print(f"Enterprises: {len(rows)}; addresses: {sum(bool(r['query']) for r in rows)}")
    if args.dry_run:
        return 0
    if not args.allow_storage:
        parser.error("Xác nhận quyền lưu dữ liệu VIETMAP trước khi dùng --allow-storage.")
    key = load_key(args.env_file)
    if not key:
        parser.error("Thiếu VIETMAP_API_KEY trong biến môi trường hoặc --env-file.")
    if args.out.resolve() in {(DATA / "danang-enterprises-staging").resolve(),
                              (ROOT / "backend" / "data" / "danang-enterprises-staging").resolve(),
                              (ROOT / "backend" / "data" / "danang-enterprises-nominatim-staging").resolve()}:
        parser.error("Chọn thư mục output riêng; không ghi đè staging Nominatim.")
    args.out.mkdir(parents=True, exist_ok=True)
    CACHE.parent.mkdir(parents=True, exist_ok=True)
    lock = CACHE.with_suffix(".lock")
    try:
        with lock.open("x", encoding="utf-8") as file:
            file.write(str(os.getpid()))
    except FileExistsError:
        parser.error("Đang có tiến trình VIETMAP hoặc lock cũ. Kiểm tra trước khi xóa lock.")

    reason, processed = "completed", 0
    try:
        cache = load_cache()
        client = VietmapV4Client(api_key=key, delay_seconds=1.0,
                                 max_search_requests=args.max_search,
                                 max_place_requests=args.max_place, max_autocomplete_requests=args.max_search,
                                 before_request=DailyRequestStats(cache))
        print("Giới hạn request tùy chọn: search/autocomplete =", args.max_search or "không giới hạn", "place =", args.max_place or "không giới hạn")
        print("Thống kê ngày (mọi key, không phải quota còn lại):", cache["daily"].get(datetime.now(ICT).date().isoformat(), {}))
        try:
            for row in rows:
                _, done = lookup_row(row, cache)
                if done:
                    continue
                if processed >= args.limit:
                    reason = "run_limit"
                    break
                result, _ = lookup_row(row, cache, client)
                processed += 1
                print(f"[{processed}/{args.limit}] row={row['source_row']} {result['geocode_status']}")
        except (VietmapStopError, VietmapRequestError) as exc:
            reason = "request_budget" if isinstance(exc, VietmapStopError) and exc.status is None else "provider_stopped"
            print(f"Dừng VIETMAP [{exc.endpoint}]: {exc}", file=sys.stderr)
        except KeyboardInterrupt:
            reason = "interrupted"
        finally:
            print("Request lần chạy:", client.counts)
            print("Thống kê ngày:", cache["daily"].get(datetime.now(ICT).date().isoformat(), {}))
            export(rows, cache, args.out, args.input, reason)
    finally:
        lock.unlink()
    return 0 if reason in {"completed", "run_limit"} else 1


if __name__ == "__main__":
    raise SystemExit(main())
