"""Thu thập mẫu danh mục doanh nghiệp Trang Vàng cho Đà Nẵng sau sáp nhập.

Input: keyword, địa bàn cũ, giới hạn trang hoặc HTML đã lưu.
Output: enterprises_raw.json (list), crawl_manifest.json, qa_report.json.
Luồng: đọc trang danh sách -> nhận diện tiêu đề/link listing -> trích field
công khai -> loại trùng theo listing ID -> lưu checkpoint và JSON.
Logic: không đồng nhất listing với pháp nhân, không đoán MST, VSIC, tọa độ.
Thư viện: urllib, robotparser, argparse, hashlib, json và BeautifulSoup.
Giới hạn: DOM có thể thay đổi; parser cần kiểm tra HTML thật. Chỉ đọc trang
được phép, tuần tự, >=5 giây, dừng khi 403/429; không vượt CAPTCHA. Quyền
tái sử dụng dữ liệu là vấn đề riêng, cần xác nhận trước khi mở rộng.
"""

import argparse
from datetime import datetime, timezone
import hashlib
import json
from pathlib import Path
import re
import time
from urllib.error import HTTPError, URLError
from urllib.parse import quote, urljoin, urlsplit, unquote, parse_qs
from urllib.request import Request, urlopen, HTTPRedirectHandler, build_opener
from urllib.robotparser import RobotFileParser

from bs4 import BeautifulSoup

BASE = "https://trangvangvietnam.com"
AGENT = "MarketResearchingWebsite/1.0"
DATA = Path(__file__).resolve().parents[2] / "backend" / "data"
PROVINCES = {"danang": "tp._đà_nẵng", "quangnam": "quảng_nam"}
LABELS = {"danang": "Đà Nẵng", "quangnam": "Quảng Nam"}
LISTING = re.compile(r"^/listings/(\d+)/[^/]+(?:\.html)?$", re.I)
INDUSTRY = re.compile(r"^NGÀNH(?:\s+NGHỀ)?\s*:\s*(.*)$", re.I)
REGION = re.compile(r"đà\s*nẵng|quảng\s*nam|việt\s*nam", re.I)


def now():
    return datetime.now(timezone.utc).isoformat()


def clean(value):
    return " ".join(str(value or "").split())


def save(path, value):
    path.parent.mkdir(parents=True, exist_ok=True)
    temp = path.with_suffix(path.suffix + ".tmp")
    temp.write_text(json.dumps(value, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    temp.replace(path)


def search_url(province, keyword, page):
    return f"{BASE}/srch/{quote(PROVINCES[province])}/{quote(keyword.strip().replace(' ', '_'))}?page={page}"


def listing_identity(h):
    for a in h.select("a[href]"):
        url = urljoin(BASE, a["href"])
        u = urlsplit(url)
        m = LISTING.fullmatch(u.path)
        if u.hostname in {"trangvangvietnam.com", "www.trangvangvietnam.com"} and m:
            return m.group(1), BASE + u.path, clean(a.get_text(" ", strip=True))
    return None


def card_fields(card):
    lines = [clean(t) for t in card.stripped_strings if clean(t)]
    industry = ""
    for i, line in enumerate(lines):
        match = INDUSTRY.match(line)
        if match:
            industry = clean(match.group(1))
            if not industry and i + 1 < len(lines):
                industry = lines[i + 1]
            break
    address = ""
    for node in card.select('[itemprop="streetAddress"], address, [itemprop="address"]'):
        value = clean(node.get_text(" ", strip=True))
        if value and REGION.search(value):
            address = value
            break
    if not address:
        # Chỉ nhận chuỗi địa chỉ dạng một dòng, có dấu phẩy và địa danh.
        # Không lấy mô tả quảng cáo dài làm địa chỉ.
        for line in lines:
            if 12 <= len(line) <= 300 and "," in line and REGION.search(line) and not INDUSTRY.match(line):
                if re.search(r"(việt\s*nam|đà\s*nẵng|quảng\s*nam)\s*\.?$", line, re.I):
                    address = line
                    break
    return industry, address


def parse_page(raw, url, province, keyword):
    soup = BeautifulSoup(raw, "html.parser")
    headings = [(h, listing_identity(h)) for h in soup.select("h2, h3")]
    headings = [(h, identity) for h, identity in headings if identity]
    total_match = re.search(r"\(([\d.,]+)\s+kết quả được tìm thấy\)", soup.get_text(" ", strip=True), re.I)
    reported = int(re.sub(r"\D", "", total_match.group(1))) if total_match else None
    if not headings and reported != 0:
        raise ValueError("Không tìm thấy tiêu đề listing; có thể DOM thay đổi hoặc trang bị chặn")
    rows, issues = [], []
    for h, (listing_id, listing_url, name) in headings:
        best = ("", "")
        selected = None
        for parent in h.parents:
            if parent.name in {"body", "html", "[document]"}:
                break
            ids = {x[0] for node in parent.select("h2, h3") if (x := listing_identity(node))}
            if ids - {listing_id}:
                break
            fields = card_fields(parent)
            if fields[0] and fields[1]:
                best, selected = fields, parent
                break
            if sum(bool(x) for x in fields) > sum(bool(x) for x in best):
                best, selected = fields, parent
        industry, address = best
        if not name or not address or not industry:
            issues.append({"listing_id": listing_id, "missing": [f for f, v in
                (("name", name), ("industry", industry), ("office_address", address)) if not v]})
        # Giữ hồ sơ thiếu địa chỉ để QA; không tự điền địa chỉ.
        if not name:
            continue
        status = "unknown"
        website = ""
        if selected is not None:
            labels = [clean(t).casefold() for t in selected.stripped_strings]
            if any("không còn chính xác" in s or "thông tin đã cũ" in s for s in labels):
                status = "stale"
            elif "xác thực" in labels:
                status = "verified_by_directory"
            for link in selected.select("a[href]"):
                candidate = urlsplit(urljoin(BASE, link["href"]))
                visible = clean(link.get_text(" ", strip=True))
                if (candidate.scheme in {"https", "http"} and candidate.hostname
                        and not candidate.hostname.endswith("trangvangvietnam.com")
                        and (visible.startswith(("www.", "https://", "http://"))
                             or visible.casefold() == candidate.hostname.casefold())):
                    website = candidate.geturl()
                    break
        rows.append({
            "source": "trangvangvietnam", "source_key": f"listing:{listing_id}",
            "name": name, "tax_code": "", "office_address": address,
            "industry_code": "", "industry_description": industry,
            "industry_group": "", "source_categories": [industry] if industry else [],
            "website": website, "listing_url": listing_url,
            "listing_status": status, "source_updated_at": None,
            "source_provinces": [LABELS[province]], "source_keywords": [keyword],
            "source_pages": [url], "fetched_at": now(),
        })
    here = urlsplit(url)
    page = int(parse_qs(here.query).get("page", ["1"])[0])
    next_url = None
    for link in soup.select("a[href]"):
        dest = urlsplit(urljoin(url, link["href"]))
        params = parse_qs(dest.query)
        if (dest.hostname in {"trangvangvietnam.com", "www.trangvangvietnam.com"}
                and unquote(dest.path) == unquote(here.path)
                and params.get("page") == [str(page + 1)]):
            next_url = search_url(province, keyword, page + 1)
            break
    return {"url": url, "province": province, "keyword": keyword, "page": page,
            "reported_results": reported, "heading_count": len(headings),
            "rows": rows, "issues": issues, "next_url": next_url,
            "html_sha256": hashlib.sha256(raw).hexdigest()}


class NoRedirect(HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


class Client:
    def __init__(self, delay):
        self.delay = max(5.0, delay)
        self.last = 0.0
        self.opener = build_opener(NoRedirect())
        raw = self.get(BASE + "/robots.txt")
        self.robots = RobotFileParser()
        self.robots.parse(raw.decode("utf-8-sig").splitlines())
        if not re.search(rb"(?im)^User-agent\s*:", raw):
            raise ValueError("robots.txt không hợp lệ")
        self.delay = max(self.delay, self.robots.crawl_delay(AGENT) or 0)

    def get(self, url):
        if not url.startswith(BASE + "/"):
            raise ValueError("URL ngoài phạm vi")
        if hasattr(self, "robots") and not self.robots.can_fetch(AGENT, url):
            raise ValueError("robots.txt không cho phép URL")
        time.sleep(max(0, self.delay - (time.monotonic() - self.last)))
        self.last = time.monotonic()
        request = Request(url, headers={"User-Agent": AGENT, "Accept": "text/html,text/plain"})
        with self.opener.open(request, timeout=25) as response:
            raw = response.read(12 * 1024 * 1024 + 1)
            if len(raw) > 12 * 1024 * 1024:
                raise ValueError("Response vượt giới hạn 12 MiB")
            return raw


def merge_pages(pages):
    entries = {}
    conflicts = []
    for page in pages:
        for row in page["rows"]:
            key = row["source_key"]
            if key not in entries:
                entries[key] = dict(row)
                continue
            prior = entries[key]
            for field in ("source_categories", "source_provinces", "source_keywords", "source_pages"):
                prior[field] = sorted(set(prior[field]) | set(row[field]))
            for field in ("name", "office_address", "industry_description", "website"):
                if not prior[field]:
                    prior[field] = row[field]
                elif row[field] and prior[field] != row[field] and field in ("name", "office_address"):
                    conflicts.append({"source_key": key, "field": field, "values": [prior[field], row[field]]})
            if row["listing_status"] == "stale":
                prior["listing_status"] = "stale"
            elif prior["listing_status"] == "unknown":
                prior["listing_status"] = row["listing_status"]
    rows = [entries[k] for k in sorted(entries)]
    for i, row in enumerate(rows, 2):
        row["source_row"] = i
    return rows, conflicts


def export(out, args, pages, error, truncated):
    rows, conflicts = merge_pages(pages)
    count = sum(len(p["rows"]) for p in pages)
    save(out / "enterprises_raw.json", rows)
    qa = {
        "pages_parsed": len(pages), "listing_occurrences": count,
        "unique_listing_ids": len(rows), "duplicates": count - len(rows),
        "with_address": sum(bool(r["office_address"]) for r in rows),
        "with_industry": sum(bool(r["industry_description"]) for r in rows),
        "stale": sum(r["listing_status"] == "stale" for r in rows),
        "missing_fields": [i for p in pages for i in p["issues"]],
        "conflicts": conflicts, "truncated": truncated, "error": error,
        "by_source_province": {LABELS[k]: {
            "reported_results": next((p["reported_results"] for p in pages if p["province"] == k), None),
            "listing_occurrences": sum(len(p["rows"]) for p in pages if p["province"] == k),
        } for k in args.province},
    }
    save(out / "qa_report.json", qa)
    save(out / "crawl_manifest.json", {
        "version": 1, "source": "trangvangvietnam", "keyword": args.keyword,
        "generated_at": now(), "mode": "offline" if args.html_dir else "live",
        "status": "partial" if error or truncated else "complete",
        "source_file": "enterprises_raw.json",
        "source_sha256": hashlib.sha256((out / "enterprises_raw.json").read_bytes()).hexdigest(),
        "total_enterprises": len(rows), "provinces": args.province,
        "pages": [{k: v for k, v in p.items() if k not in {"rows", "issues"}} for p in pages],
    })
    print(json.dumps(qa, ensure_ascii=False, indent=2))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--keyword", default="may mặc")
    parser.add_argument("--province", choices=PROVINCES, nargs="+", default=list(PROVINCES))
    parser.add_argument("--max-pages", type=int, default=3)
    parser.add_argument("--delay", type=float, default=5.0)
    parser.add_argument("--output", type=Path)
    parser.add_argument("--html-dir", type=Path, help="HTML đã lưu: danang-1.html, quangnam-1.html, ...")
    parser.add_argument("--resume", action="store_true", help="Dùng checkpoint theo từng trang; không gửi lại URL đã đọc")
    parser.add_argument("--live", action="store_true", help="Cho phép gửi request trực tiếp")
    args = parser.parse_args()
    if not args.keyword.strip() or not 1 <= args.max_pages <= 3 or not 5 <= args.delay <= 120:
        parser.error("keyword không rỗng; max-pages 1..3; delay 5..120 giây")
    if bool(args.html_dir) == bool(args.live):
        parser.error("Chọn đúng một chế độ --live hoặc --html-dir")
    if args.html_dir and not args.html_dir.is_dir():
        parser.error("Không tìm thấy thư mục HTML")
    slug = re.sub(r"[^\w-]+", "_", args.keyword.strip().casefold())
    out = args.output or DATA / "trangvang-enterprises" / slug
    if (out / "crawl_manifest.json").exists() and not args.resume:
        parser.error("Output đã tồn tại; dùng --resume hoặc thư mục --output khác")
    pages, error, truncated = [], None, False
    client = None
    try:
        for province in dict.fromkeys(args.province):
            url = search_url(province, args.keyword, 1)
            for n in range(1, args.max_pages + 1):
                cache_name = f"{province}-{n}-" + hashlib.sha256(url.encode()).hexdigest()[:12] + ".json"
                checkpoint = out / "checkpoints" / cache_name
                if args.resume and checkpoint.exists():
                    page = json.loads(checkpoint.read_text(encoding="utf-8"))
                    if page.get("url") != url or page.get("keyword") != args.keyword or page.get("province") != province:
                        raise ValueError("Checkpoint sai phạm vi")
                else:
                    if args.html_dir:
                        raw = (args.html_dir / f"{province}-{n}.html").read_bytes()
                    else:
                        if client is None:
                            client = Client(args.delay)
                        raw = client.get(url)
                    page = parse_page(raw, url, province, args.keyword)
                    save(checkpoint, page)
                pages.append(page)
                print(f"{province} page={n} listings={len(page['rows'])} reported={page['reported_results']}")
                url = page["next_url"]
                if not url:
                    # Trang có tổng nhiều hơn số đã đọc nhưng không tìm thấy link tiếp.
                    seen = sum(len(p["rows"]) for p in pages if p["province"] == province)
                    if page["reported_results"] is not None and seen < page["reported_results"]:
                        truncated = True
                    break
                if n == args.max_pages:
                    truncated = True
    except HTTPError as exc:
        error = f"HTTP {exc.code}; dừng, không tự thử vượt chặn. Retry-After: {exc.headers.get('Retry-After', 'N/A')}"
    except (URLError, OSError, ValueError) as exc:
        error = str(exc)
    export(out, args, pages, error, truncated)
    if error:
        raise SystemExit(1)


if __name__ == "__main__":
    main()
