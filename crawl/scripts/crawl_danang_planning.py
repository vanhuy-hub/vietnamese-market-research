"""Thu thập lớp 0–8 của bản đồ quy hoạch Đà Nẵng.

Giai đoạn 1: lớp 5 (đất quy hoạch chung), 8 (ranh giới đồ án phân khu).
Giai đoạn 2: lớp 6 (đất quy hoạch phân khu), 7 (ranh giới đồ án chi tiết).
Giai đoạn 3: lớp 4 (đất quy hoạch chi tiết).
Giai đoạn 4: lớp 0–2 (đường quy hoạch), 3 (kiến trúc).
Kiểm tra hình học theo geometryType thực tế trong metadata của từng lớp.
Mỗi nhóm lớp có thư mục snapshot riêng; không ghi đè dữ liệu giai đoạn trước.

Input: ArcGIS MapServer công khai, --layers, --batch-size, --output, --resume.
Output: metadata gốc, danh sách OBJECTID, từng batch GeoJSON, manifest và QA.
Luồng: đọc metadata -> đếm và lấy ID -> tải theo nhóm ID -> đối chiếu đủ ID
và cấu trúc tọa độ -> lưu checkpoint -> kiểm tra lại nguồn -> đánh dấu hoàn tất.
Logic: không dùng offset dễ trùng/mất dòng; giữ nguyên thuộc tính nguồn, không
suy diễn loại đất hay hiệu lực pháp lý. Snapshot chưa hoàn tất không được import.
Bản ghi thiếu hình học vẫn được giữ nguyên để đối chiếu ID; manifest đánh dấu
geometry_issues và QA yêu cầu loại riêng khỏi lớp bản đồ, không tạo hình giả.
Thư viện: chỉ Python standard library (urllib, json, pathlib, hashlib, time).
Lưu ý: API có thể đổi schema hoặc dữ liệu giữa các request. Kiểm tra ID không
chứng minh snapshot nhất quán về thuộc tính; topology cần kiểm tra bằng PostGIS.
Chỉ dùng nguồn được phép; dừng nếu 403/429, không vượt kiểm soát truy cập.
"""

import argparse
from datetime import datetime, timezone
import hashlib
import json
import math
from pathlib import Path
import time
from urllib.error import HTTPError, URLError
from urllib.parse import urlencode, urlsplit
from urllib.request import Request, build_opener, HTTPRedirectHandler
from urllib.robotparser import RobotFileParser

BASE = (
    "https://thongtinquyhoachxaydung.danang.gov.vn/arcgis/rest/services/"
    "SoXayDung/QuyHoachDoThi/MapServer"
)
ORIGIN = "https://" + urlsplit(BASE).netloc
AGENT = "MarketResearchingWebsite/1.0 (planning research)"
OUT = Path(__file__).resolve().parents[2] / "backend" / "data" / "danang-planning-staging"
LAYERS = {
    0: "detailed_planned_roads",
    1: "general_planned_roads",
    2: "subdivision_planned_roads",
    3: "architecture",
    4: "detailed_land_use",
    5: "general_land_use",
    6: "subdivision_land_use",
    7: "detailed_project_boundary",
    8: "subdivision_project_boundary",
}
# Các đường thuộc lớp 0–2 phải là polyline; lớp kiến trúc lấy kiểu
# thực tế từ metadata thay vì áp đặt polygon khi chưa xác minh nguồn.
GEOMETRY_TYPES = {
    "esriGeometryPolygon", "esriGeometryPolyline",
    "esriGeometryPoint", "esriGeometryMultipoint",
}
MAX_BYTES = 64 * 1024 * 1024
VERSION = 1


def now():
    return datetime.now(timezone.utc).isoformat()


def digest(raw):
    return hashlib.sha256(raw).hexdigest()


def save_bytes(path, raw):
    path.parent.mkdir(parents=True, exist_ok=True)
    temp = path.with_suffix(path.suffix + ".tmp")
    temp.write_bytes(raw)
    temp.replace(path)


def save_json(path, data):
    save_bytes(path, json.dumps(data, ensure_ascii=False, indent=2, allow_nan=False).encode("utf-8"))


def load_json(path):
    return json.loads(path.read_bytes())


class NoRedirect(HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        # Không tự chuyển sang host hoặc trang đăng nhập ngoài nguồn.
        return None


class Client:
    def __init__(self, delay):
        self.delay = max(2.0, delay)
        self.last_request = 0.0
        self.opener = build_opener(NoRedirect())
        self.robots = None
        self.robots_status = None

    def fetch(self, url):
        if urlsplit(url).netloc != urlsplit(BASE).netloc or not url.startswith(ORIGIN + "/"):
            raise ValueError("URL ngoài nguồn đã duyệt")
        for attempt in range(3):
            time.sleep(max(0, self.delay - (time.monotonic() - self.last_request)))
            self.last_request = time.monotonic()
            try:
                req = Request(url, headers={"User-Agent": AGENT, "Accept": "application/json, text/plain, */*"})
                with self.opener.open(req, timeout=90) as response:
                    raw = response.read(MAX_BYTES + 1)
                if len(raw) > MAX_BYTES:
                    raise ValueError("Response quá lớn; giảm --batch-size ở snapshot mới")
                return raw
            except HTTPError as exc:
                # 403/429 không retry; 404 được xử lý riêng với robots.txt.
                if exc.code not in (500, 502, 503, 504) or attempt == 2:
                    raise
            except (URLError, TimeoutError):
                if attempt == 2:
                    raise
            time.sleep(3 * 2 ** attempt)
        raise RuntimeError("Không tải được nguồn")

    def check_robots(self):
        url = ORIGIN + "/robots.txt"
        parser = RobotFileParser(url)
        try:
            raw = self.fetch(url)
            parser.parse(raw.decode("utf-8-sig").splitlines())
            self.robots_status = "checked"
        except HTTPError as exc:
            if exc.code not in (404, 410):
                raise
            parser.parse([])
            self.robots_status = f"not_present_{exc.code}"
        self.robots = parser
        delay = parser.crawl_delay(AGENT) or parser.crawl_delay("*") or 0
        rate = parser.request_rate(AGENT) or parser.request_rate("*")
        self.delay = max(self.delay, delay, rate.seconds / rate.requests if rate and rate.requests else 0)

    def get(self, path="", **params):
        url = BASE + path + "?" + urlencode(params)
        if not self.robots or not self.robots.can_fetch(AGENT, url):
            raise ValueError("robots.txt không cho phép request: " + path)
        raw = self.fetch(url)
        data = json.loads(raw)
        if not isinstance(data, dict):
            raise ValueError("API không trả object JSON")
        if "error" in data:
            err = data["error"]
            raise ValueError(f"ArcGIS error {err.get('code')}: {err.get('message')}")
        return data, raw


def integer_id(value):
    if isinstance(value, bool) or not isinstance(value, (int, str)):
        raise ValueError("OBJECTID không hợp lệ")
    if isinstance(value, str) and not value.isdecimal():
        raise ValueError("OBJECTID không hợp lệ")
    result = int(value)
    if result < 0:
        raise ValueError("OBJECTID âm")
    return result


def layer_info(metadata, layer):
    kind = metadata.get("geometryType")
    allowed = ({"esriGeometryPolyline"} if layer in (0, 1, 2)
               else GEOMETRY_TYPES if layer == 3
               else {"esriGeometryPolygon"})
    if metadata.get("id") != layer or kind not in allowed:
        raise ValueError(f"Lớp {layer}: sai ID hoặc geometryType không hỗ trợ: {kind}")
    if "query" not in str(metadata.get("capabilities", "")).lower():
        raise ValueError(f"Lớp {layer}: không công bố quyền Query")
    formats = str(metadata.get("supportedQueryFormats", "")).lower()
    if formats and "geojson" not in formats:
        raise ValueError(f"Lớp {layer}: không công bố hỗ trợ GeoJSON")
    fields = metadata.get("fields") or []
    candidates = [f["name"] for f in fields if f.get("type") == "esriFieldTypeOID"]
    oid = metadata.get("objectIdField") or metadata.get("objectIdFieldName")
    if not oid and len(candidates) == 1:
        oid = candidates[0]
    if not oid or oid not in candidates:
        raise ValueError(f"Lớp {layer}: chưa xác định được trường OBJECTID")
    limit = metadata.get("maxRecordCount", 1000)
    if isinstance(limit, bool) or not isinstance(limit, int) or limit < 1:
        raise ValueError("maxRecordCount không hợp lệ")
    return oid, limit


def query_ids(client, layer, oid):
    path = f"/{layer}/query"
    count, _ = client.get(path, where="1=1", returnCountOnly="true", f="json")
    data, raw = client.get(path, where="1=1", returnIdsOnly="true", f="json")
    values = data.get("objectIds")
    if not isinstance(values, list) or data.get("exceededTransferLimit"):
        raise ValueError("Danh sách ID không đầy đủ")
    if data.get("objectIdFieldName", oid).casefold() != oid.casefold():
        raise ValueError("Trường OBJECTID khác metadata")
    ids = sorted(integer_id(value) for value in values)
    if len(set(ids)) != len(ids) or count.get("count") != len(ids):
        raise ValueError("ID trùng hoặc số lượng không khớp returnCountOnly")
    return ids, raw


def position_valid(pos):
    return (
        isinstance(pos, list) and len(pos) in (2, 3)
        and all(type(v) in (int, float) and math.isfinite(v) for v in pos)
        and -180 <= pos[0] <= 180 and -90 <= pos[1] <= 90
    )


class EmptyGeometryError(ValueError):
    """Nguồn trả bản ghi có ID nhưng thiếu hình học."""


def validate_geometry(geom, geometry_type="esriGeometryPolygon"):
    if geom is None:
        raise EmptyGeometryError("Geometry null")
    if not isinstance(geom, dict):
        raise ValueError("Geometry không hợp lệ")
    coords = geom.get("coordinates")
    kind = geom.get("type")
    if geometry_type == "esriGeometryPolyline":
        if kind not in ("LineString", "MultiLineString"):
            raise ValueError("Geometry không phải LineString/MultiLineString")
        if coords is None or coords == []:
            raise EmptyGeometryError("Line rỗng")
        lines = [coords] if kind == "LineString" else coords
        if not isinstance(lines, list):
            raise ValueError("Line sai cấu trúc")
        for line in lines:
            if line is None or line == []:
                raise EmptyGeometryError("Line thiếu tọa độ")
            if (not isinstance(line, list) or len(line) < 2
                    or not all(position_valid(pos) for pos in line)):
                raise ValueError("Line sai cấu trúc hoặc tọa độ ngoài WGS84")
        return

    if geometry_type in ("esriGeometryPoint", "esriGeometryMultipoint"):
        expected = "Point" if geometry_type == "esriGeometryPoint" else "MultiPoint"
        if kind != expected:
            raise ValueError(f"Geometry không phải {expected}")
        if coords is None or coords == []:
            raise EmptyGeometryError("Point thiếu tọa độ")
        points = [coords] if kind == "Point" else coords
        if not isinstance(points, list) or not all(position_valid(pos) for pos in points):
            raise ValueError("Point sai cấu trúc hoặc tọa độ ngoài WGS84")
        return

    if geometry_type != "esriGeometryPolygon":
        raise ValueError("geometryType không hỗ trợ")
    if kind == "Polygon":
        polygons = [coords]
    elif geom.get("type") == "MultiPolygon":
        polygons = coords
    else:
        raise ValueError("Geometry không phải Polygon/MultiPolygon")
    if polygons is None or polygons == []:
        raise EmptyGeometryError("Polygon rỗng")
    if not isinstance(polygons, list):
        raise ValueError("Polygon sai cấu trúc")
    for poly in polygons:
        if poly is None or poly == []:
            raise EmptyGeometryError("Polygon thiếu ring")
        if not isinstance(poly, list):
            raise ValueError("Polygon sai cấu trúc")
        for ring in poly:
            if (not isinstance(ring, list) or len(ring) < 4
                    or not all(position_valid(pos) for pos in ring) or ring[0] != ring[-1]):
                raise ValueError("Ring không khép kín hoặc tọa độ ngoài WGS84")


def validate_batch(data, expected, oid, geometry_issues=None,
                   geometry_type="esriGeometryPolygon"):
    if data.get("exceededTransferLimit") or (data.get("properties") or {}).get("exceededTransferLimit"):
        raise ValueError("ArcGIS cắt bớt kết quả")
    crs = data.get("crs")
    if crs is not None:
        name = str(crs.get("properties", {}).get("name", "")).upper()
        if name not in ("EPSG:4326", "URN:OGC:DEF:CRS:EPSG::4326", "URN:OGC:DEF:CRS:OGC:1.3:CRS84", "OGC:CRS84"):
            raise ValueError("GeoJSON CRS không phải WGS84: " + name)
    features = data.get("features")
    if data.get("type") != "FeatureCollection" or not isinstance(features, list):
        raise ValueError("Không phải GeoJSON FeatureCollection")
    actual = set()
    for feature in features:
        if feature.get("type") != "Feature" or not isinstance(feature.get("properties"), dict):
            raise ValueError("Feature không hợp lệ")
        props = feature["properties"]
        keys = [k for k in props if k.casefold() == oid.casefold()]
        if len(keys) != 1:
            raise ValueError("Feature thiếu hoặc mơ hồ OBJECTID")
        value = integer_id(props[keys[0]])
        if value in actual:
            raise ValueError(f"Trùng OBJECTID {value}")
        actual.add(value)
        try:
            validate_geometry(feature.get("geometry"), geometry_type)
        except EmptyGeometryError as exc:
            # Chỉ chấp nhận lưu raw khi thiếu hình học. Sai SRID, tọa độ,
            # cấu trúc khác hoặc thiếu/trùng ID vẫn là lỗi dừng crawler.
            if geometry_issues is None:
                raise
            geometry_issues.append({"object_id": value, "reason": str(exc)})
    if actual != set(expected):
        raise ValueError(f"Batch thiếu {len(set(expected) - actual)}, thừa {len(actual - set(expected))} ID")
    return len(features)


def crawl_layer(client, root, manifest, layer, requested_size):
    key = str(layer)
    metadata, raw = client.get(f"/{layer}", f="pjson")
    oid, limit = layer_info(metadata, layer)
    ids, raw_ids = query_ids(client, layer, oid)
    size = min(requested_size, limit)
    # Metadata nguyên bản phục vụ renderer, legend, field và SRID ở bước import.
    meta_path = root / "metadata" / f"layer_{layer}.json"
    ids_path = root / "metadata" / f"layer_{layer}_ids.json"
    old = manifest["layers"].get(key)
    if old:
        if (old["oid_field"] != oid or old["batch_size"] != size
                or load_json(ids_path).get("objectIds") is None
                or sorted(integer_id(v) for v in load_json(ids_path)["objectIds"]) != ids
                or digest(meta_path.read_bytes()) != old["metadata_sha256"]
                or digest(ids_path.read_bytes()) != old["ids_sha256"]
                or json.loads(meta_path.read_bytes()) != metadata):
            raise ValueError(f"Lớp {layer}: nguồn/schema hoặc batch-size đã đổi. Dùng --output mới.")
        entry = old
    else:
        save_bytes(meta_path, raw)
        save_bytes(ids_path, raw_ids)
        entry = {
            "id": layer, "kind": LAYERS[layer], "name": metadata.get("name"),
            "source_url": f"{BASE}/{layer}", "query_url": f"{BASE}/{layer}/query",
            "oid_field": oid, "geometry_type": metadata["geometryType"], "out_srid": 4326,
            "expected_count": len(ids), "batch_size": size,
            "metadata": meta_path.relative_to(root).as_posix(),
            "metadata_sha256": digest(raw), "ids_file": ids_path.relative_to(root).as_posix(),
            "ids_sha256": digest(raw_ids), "batches": {}, "status": "in_progress",
        }
        manifest["layers"][key] = entry
    entry["status"] = "in_progress"
    save_json(root / "manifest.json", manifest)
    for start in range(0, len(ids), size):
        batch = ids[start:start + size]
        index = start // size + 1
        path = root / "raw" / f"layer_{layer}" / f"batch_{index:04}.geojson"
        checkpoint = entry["batches"].get(str(index))
        geometry_issues = []
        if checkpoint:
            raw_batch = path.read_bytes()
            if digest(raw_batch) != checkpoint["sha256"]:
                raise ValueError(f"Checkpoint bị thay đổi: {path}")
            validate_batch(json.loads(raw_batch), batch, oid, geometry_issues,
                           geometry_type=metadata["geometryType"])
            # Checkpoint cũ vẫn tương thích; cập nhật QA từ raw đã xác minh hash.
            if checkpoint.get("geometry_issues") != geometry_issues:
                checkpoint["geometry_issues"] = geometry_issues
                save_json(root / "manifest.json", manifest)
        else:
            data, raw_batch = client.get(
                f"/{layer}/query", where="1=1", objectIds=",".join(map(str, batch)),
                outFields="*", returnGeometry="true", outSR=4326, f="geojson",
            )
            validate_batch(data, batch, oid, geometry_issues,
                           geometry_type=metadata["geometryType"])
            save_bytes(path, raw_batch)
            entry["batches"][str(index)] = {
                "path": path.relative_to(root).as_posix(), "count": len(batch),
                "sha256": digest(raw_batch), "captured_at": now(),
                "geometry_issues": geometry_issues,
            }
            save_json(root / "manifest.json", manifest)
        if geometry_issues:
            print(f"Layer {layer}, batch {index}: {len(geometry_issues)} hình học thiếu; giữ raw để rà soát", flush=True)
        print(f"Layer {layer}: {start + len(batch)}/{len(ids)}", flush=True)

    # Kiểm tra lại danh sách ID để không công bố snapshot bị thiếu do nguồn thay đổi.
    final_ids, _ = query_ids(client, layer, oid)
    final_meta, _ = client.get(f"/{layer}", f="pjson")
    if final_ids != ids or final_meta != metadata:
        raise ValueError(f"Lớp {layer}: nguồn thay đổi trong lúc tải; tạo snapshot mới")
    entry["downloaded_count"] = sum(item["count"] for item in entry["batches"].values())
    if entry["downloaded_count"] != len(ids):
        raise ValueError("Số lượng checkpoint không khớp")
    entry["geometry_issue_count"] = sum(len(item.get("geometry_issues", []))
                                        for item in entry["batches"].values())
    entry["geometry_candidate_count"] = entry["downloaded_count"] - entry["geometry_issue_count"]
    entry["status"] = "complete"
    entry["completed_at"] = now()
    save_json(root / "manifest.json", manifest)


def default_output(layers):
    # Giữ đường dẫn cũ cho giai đoạn 1, tách manifest theo tập lớp.
    selected = sorted(set(layers))
    if selected == [5, 8]:
        return OUT
    suffix = "-".join(map(str, selected))
    return OUT.with_name(f"{OUT.name}-layers-{suffix}")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--layers", nargs="+", type=int, choices=LAYERS, default=[5, 8])
    parser.add_argument("--batch-size", type=int, default=100)
    parser.add_argument("--delay", type=float, default=2.0)
    parser.add_argument("--output", type=Path,
                        help="Thư mục riêng của snapshot; mặc định theo nhóm layer")
    parser.add_argument("--resume", action="store_true")
    args = parser.parse_args()
    if not 1 <= args.batch_size <= 250 or not math.isfinite(args.delay) or args.delay < 2:
        parser.error("batch-size từ 1 đến 250; delay ít nhất 2 giây")
    layers = sorted(set(args.layers))
    root = (args.output or default_output(layers)).resolve()
    path = root / "manifest.json"
    if args.resume:
        if not path.is_file():
            parser.error("--resume yêu cầu manifest.json đã có")
        manifest = load_json(path)
        if (manifest.get("version") != VERSION or manifest.get("source_url") != BASE
                or manifest.get("requested_layers") != layers):
            parser.error("Manifest không cùng nguồn/phiên bản/danh sách lớp")
        if manifest.get("status") == "complete":
            parser.error("Snapshot đã hoàn tất; dùng --output mới nếu muốn lấy bản chụp mới")
    else:
        if root.exists() and any(root.iterdir()):
            parser.error("Output đã có dữ liệu; dùng --resume hoặc --output thư mục mới")
        manifest = {
            "version": VERSION, "source_url": BASE, "requested_layers": layers,
            "started_at": now(), "status": "in_progress", "layers": {},
        }
    manifest["status"] = "in_progress"
    manifest.pop("error", None)
    manifest.pop("completed_at", None)
    save_json(path, manifest)
    try:
        client = Client(args.delay)
        client.check_robots()
        manifest["robots_status"] = client.robots_status
        manifest["delay_seconds"] = client.delay
        service, raw = client.get(f="pjson")
        available = {item["id"] for item in service.get("layers", [])}
        if not set(layers) <= available:
            raise ValueError("MapServer không chứa đủ layer yêu cầu")
        service_path = root / "metadata" / "service.json"
        if args.resume and service_path.exists() and load_json(service_path) != service:
            raise ValueError("Metadata MapServer đã đổi; dùng --output mới")
        save_bytes(service_path, raw)
        manifest["service_metadata_sha256"] = digest(raw)
        for layer in layers:
            crawl_layer(client, root, manifest, layer, args.batch_size)
        report = {
            "status": "complete", "checked_at": now(),
            "layers": {key: {"expected_count": row["expected_count"],
                             "downloaded_count": row["downloaded_count"],
                             "batch_count": len(row["batches"]),
                             "geometry_issue_count": row["geometry_issue_count"],
                             "geometry_candidate_count": row["geometry_candidate_count"],
                             "requires_geometry_review": row["geometry_issue_count"] > 0}
                       for key, row in manifest["layers"].items()},
            "checks": ["unique_object_ids", "exact_batch_id_coverage", "geometry_coordinate_structure_or_flagged_missing",
                       "count_matches_ids", "source_ids_and_metadata_rechecked"],
            "not_checked": ["topology_validity", "post_merger_ward_coverage", "legal_effectiveness",
                            "attribute_snapshot_consistency", "redistribution_permission"],
        }
        report["requires_geometry_review"] = any(
            row["requires_geometry_review"] for row in report["layers"].values())
        manifest["requires_geometry_review"] = report["requires_geometry_review"]
        save_json(root / "qa_report.json", report)
        manifest["status"] = "complete"
        manifest["completed_at"] = now()
        print(f"Hoàn tất: {root}", flush=True)
    except (Exception, KeyboardInterrupt) as exc:
        manifest["status"] = "incomplete"
        manifest["error"] = f"{type(exc).__name__}: {exc}"
        save_json(root / "qa_report.json", {"status": "incomplete", "checked_at": now(),
                                          "error": manifest["error"]})
        print("Dừng; checkpoint được giữ lại:", manifest["error"], flush=True)
        return_code = 1
    else:
        return_code = 0
    finally:
        save_json(path, manifest)
    return return_code


if __name__ == "__main__":
    raise SystemExit(main())
