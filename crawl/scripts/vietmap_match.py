"""Đánh giá ứng viên geocode VIETMAP, không gọi mạng và không ghi database.

Input: row doanh nghiệp có name, query/office_address; candidates đã giải mã từ
VIETMAP (name, address, lat/lon, refid, raw_data/metadata).
Output: các trường staging của geocode_danang_enterprises.py; không xác minh
tọa độ và không đưa tâm đường/KCN vào suggested_latitude/longitude.

Luồng: chuẩn hóa tiếng Việt, đối chiếu địa bàn và từng thành phần địa chỉ
(số nhà + đường hoặc số lô + tên KCN), loại POI không cụ thể và giữ tất cả
ứng viên phục vụ rà soát. Nếu nhiều điểm mạnh khác nhau, không chọn thay người
dùng. Chỉ dùng thư viện chuẩn (math, re, unicodedata).
Giới hạn: địa chỉ lịch sử có thể khác địa chỉ hiện hành, dữ liệu nguồn có thể
thiếu trường. Khi chưa đủ căn cứ thì không suy diễn tọa độ; bước nhập GIS phải
kiểm tra ST_Covers và kiểm tra xung đột tọa độ giữa nhiều doanh nghiệp.
"""

import math
import re
import unicodedata


def fold(value):
    text = unicodedata.normalize("NFD", str(value or "").casefold())
    return "".join(c for c in text if not unicodedata.combining(c)).replace("đ", "d")


def label(value):
    return " ".join(re.findall(r"[a-z0-9]+", fold(value)))


def street_label(value):
    result = re.sub(r"^duong\s+", "", label(value))
    result = re.sub(r"^so\s+0+(\d+)$", r"so \1", result)
    return result


def park_label(value):
    return re.sub(r"^(?:khu cong nghiep|kcn)\s+", "", label(value))


def number_label(value):
    # Không xóa dấu "/" giữa các số: số 12/3 khác số 123.
    return re.sub(r"\s+", "", fold(value).strip())


def company_label(value):
    return re.sub(
        r"^(?:(?:cong ty|cty|doanh nghiep|dn|tnhh|mtv|co phan|cp|tu nhan|dntn)\s+)+",
        "",
        label(value),
    )


_HOUSE = r"(?:k\s*)?\d+[a-z]?(?:[/.-]\d+[a-z]?)*"
_LOT = r"[a-z0-9]+(?:[/.-][a-z0-9]+)*"
_HOUSE_PREFIX = re.compile(rf"^(?:so\s+nha\s+|so\s+)?({_HOUSE})(?:\s+(.+))?$")
_LOT_PREFIX = re.compile(rf"^lo\s+({_LOT})(?:\s+(.+))?$")


def split_address(value):
    text = fold(value)
    # Các dòng có "Lô D3 đường số 4 KCN Hòa Khánh" vẫn tách được
    # mà không biến đường số 4 thành số nhà 4.
    text = re.sub(r"\s+(?=(?:khu cong nghiep|kcn)\s)", ", ", text)
    text = re.sub(r"(\blo\s+[a-z0-9/.-]+)\s+(?=duong\s)", r"\1, ", text)
    parts = {
        "house_number": "",
        "lot": "",
        "street": "",
        "industrial_park": "",
        "locality": [],
    }
    for piece in re.split(r",|;|\s+-\s+|\n", text):
        piece = " ".join(piece.strip().split())
        if not piece:
            continue
        if re.match(r"^(?:khu cong nghiep|kcn)\s+", piece):
            parts["industrial_park"] = parts["industrial_park"] or piece
            continue
        lot = _LOT_PREFIX.fullmatch(piece)
        if lot:
            parts["lot"] = parts["lot"] or lot.group(1)
            tail = lot.group(2)
            if tail and tail.startswith("duong "):
                parts["street"] = parts["street"] or tail
            continue
        if piece.startswith("duong "):
            parts["street"] = parts["street"] or piece
            continue
        number = _HOUSE_PREFIX.fullmatch(piece)
        if number:
            parts["house_number"] = parts["house_number"] or number.group(1)
            if number.group(2):
                parts["street"] = parts["street"] or number.group(2)
            continue
        if label(piece) not in {"viet nam", "da nang", "thanh pho da nang"}:
            parts["locality"].append(piece)
    # Ví dụ số nhà đứng riêng rồi tên đường không có chữ "Đường".
    if parts["house_number"] and not parts["street"] and parts["locality"]:
        possible = parts["locality"][0]
        if not re.match(r"^(?:p|q|x|h|tp|phuong|quan|xa|huyen|tinh)\b", possible):
            parts["street"] = possible
            parts["locality"] = parts["locality"][1:]
    return parts


def coordinate(candidate, *keys):
    for key in keys:
        value = candidate.get(key)
        if value is None or isinstance(value, bool):
            continue
        try:
            number = float(value)
        except (ValueError, TypeError):
            continue
        if math.isfinite(number):
            return number
    return None


def address_data(candidate):
    """Ưu tiên trường cấu trúc từ API detail, đồng thời giữ display để đối chiếu."""
    raw = candidate.get("raw_data")
    if not isinstance(raw, dict):
        raw = {}
    details = candidate.get("address")
    if not isinstance(details, dict):
        details = {}
    fields = {**raw, **details}
    for key in ("hs_num", "house_number", "street", "road", "city", "province",
                "district", "ward", "industrial_park", "lot", "lot_number"):
        if candidate.get(key):
            fields[key] = candidate[key]

    texts = [
        candidate.get("matched_address"),
        candidate.get("address") if isinstance(candidate.get("address"), str) else "",
        raw.get("display"), raw.get("address"),
    ]
    display = next((str(v) for v in texts if isinstance(v, str) and v.strip()), "")
    parts = split_address(display)
    house = fields.get("hs_num") or fields.get("house_number")
    lot = fields.get("lot") or fields.get("lot_number")
    if house:
        normalized_house = fold(house).strip()
        lot_in_house = _LOT_PREFIX.fullmatch(normalized_house)
        if lot_in_house:
            parts["lot"] = lot_in_house.group(1)
        elif re.fullmatch(_HOUSE, normalized_house):
            parts["house_number"] = normalized_house
    if lot:
        parts["lot"] = re.sub(r"^lo\s+", "", fold(lot))
    if fields.get("street") or fields.get("road"):
        parts["street"] = fields.get("street") or fields.get("road")
    if fields.get("industrial_park"):
        parts["industrial_park"] = fields["industrial_park"]
    locality = [label(v) for v in re.split(r",|;", display)]
    locality += [label(fields.get(k)) for k in ("city", "province", "district", "ward")]
    # Một số API trả address (administrative) khác với display.
    if isinstance(raw.get("address"), str):
        locality += [label(v) for v in re.split(r",|;", raw["address"])]
    return display, parts, locality, fields


def match(row, candidate):
    source_address = row.get("query") or row.get("office_address") or ""
    source = split_address(source_address)
    display, actual, locality, fields = address_data(candidate)
    lat = coordinate(candidate, "latitude", "lat")
    lon = coordinate(candidate, "longitude", "lon", "lng")
    # Chỉ là kiểm tra sơ bộ tọa độ hữu hạn/vùng Việt Nam; không thay ST_Covers.
    if lat is None or lon is None or not (8 <= lat <= 24 and 102 <= lon <= 110):
        return 0, "invalid_coordinate", "invalid_coordinate"

    city_ok = any(v in {"da nang", "thanh pho da nang", "tp da nang"} for v in locality)
    historic = "quang nam" in label(row.get("office_address"))
    if not city_ok and historic:
        city_ok = any(v in {"quang nam", "tinh quang nam"} for v in locality)
    if not city_ok:
        return 0, "unconfirmed_locality", "city_not_matched"

    name = candidate.get("name") or fields.get("name") or ""
    kind = {label(candidate.get(k) or fields.get(k)) for k in
            ("category", "type", "address_type", "addresstype")}
    coarse = {"highway", "road", "street", "motorway", "industrial park",
              "industrial area", "landuse", "boundary", "place", "city",
              "suburb", "ward", "district", "province", "neighbourhood",
              "industrial", "khu cong nghiep", "duong", "xa", "phuong"}
    candidate_label = label(name)
    park = source["industrial_park"]
    street = source["street"]
    park_ok = bool(park and park_label(park) == park_label(actual["industrial_park"]))
    street_ok = bool(street and street_label(street) == street_label(actual["street"]))
    # Không xếp hạng một đối tượng chính là đường/KCN thay vì địa chỉ doanh nghiệp.
    is_named_coarse = bool(candidate_label and (
        (street and street_label(name) == street_label(street))
        or (park and park_label(name) == park_label(park))
        or re.match(r"^(?:khu cong nghiep|kcn)\s+", candidate_label)
    ))
    if kind & coarse or is_named_coarse:
        if park_ok:
            return 0, "industrial_park_approximate", "coarse_park_no_point"
        if street_ok:
            return 0, "street_approximate", "coarse_street_no_point"
        return 0, "unconfirmed_match", "coarse_feature"

    # Khi số nhà/lô không trùng, tuyệt đối không chấp nhận chỉ vì tên doanh nghiệp trùng.
    house = source["house_number"]
    lot = source["lot"]
    if house and number_label(house) != number_label(actual["house_number"]):
        return 0, "unconfirmed_match", "house_number_mismatch_or_missing"
    if lot and number_label(lot) != number_label(actual["lot"]):
        return 0, "unconfirmed_match", "lot_mismatch_or_missing"
    if street and not street_ok:
        return 0, "unconfirmed_match", "street_mismatch_or_missing"
    if park and not park_ok:
        return 0, "unconfirmed_match", "industrial_park_mismatch_or_missing"

    # Nếu có trường ward rõ ràng từ hai phía nhưng không trùng, không tự suy ra
    # ánh xạ xã/phường cũ mới. Cho người dùng duyệt hoặc xác minh từ nguồn khác.
    wards = [re.sub(r"^(?:p|x|phuong|xa)\s+", "", label(v))
             for v in source["locality"]
             if re.match(r"^(?:p|x|phuong|xa)\b", label(v))]
    candidate_ward = re.sub(r"^(?:p|x|phuong|xa)\s+", "", label(fields.get("ward")))
    if wards and candidate_ward and candidate_ward not in wards:
        return 0, "unconfirmed_locality", "ward_mismatch_review"

    specific = (bool(house and street_ok) or bool(lot and park_ok))
    if not specific:
        if street_ok:
            return 0, "street_approximate", "specific_address_not_confirmed"
        if park_ok:
            return 0, "industrial_park_approximate", "specific_address_not_confirmed"
        return 0, "unconfirmed_match", "specific_address_not_confirmed"

    company = company_label(row.get("name"))
    same_company = bool(company and len(company) >= 4 and company == company_label(name))
    # Nếu ứng viên là tên một doanh nghiệp khác, đừng coi đó là tọa độ doanh nghiệp đang tra.
    if name and re.match(r"^(?:cong ty|cty|tnhh|doanh nghiep|dntn)\b", label(name)) and not same_company:
        return 0, "unconfirmed_match", "other_company_name"
    return (3, "company_match_candidate" if same_company else "address_match_candidate",
            "specific_company_address" if same_company else "specific_address")


def evaluate(row: dict, candidates: list[dict]) -> dict:
    """Kết quả staging; caller điền query_history, geocoded_at và trạng thái pending."""
    evaluated = []
    for candidate in candidates:
        if not isinstance(candidate, dict):
            continue
        lat = coordinate(candidate, "latitude", "lat")
        lon = coordinate(candidate, "longitude", "lon", "lng")
        display, _, _, _ = address_data(candidate)
        rank, accuracy, reason = match(row, candidate)
        evaluated.append({
            **candidate,
            "latitude": lat,
            "longitude": lon,
            "matched_address": display,
            "precision_rank": rank,
            "location_accuracy": accuracy,
            "match_reason": reason,
        })
    evaluated.sort(key=lambda item: -item["precision_rank"])
    strongest = [item for item in evaluated if item["precision_rank"] == 3]
    distinct = {(item["latitude"], item["longitude"]) for item in strongest}
    suggestion = strongest[0] if len(distinct) == 1 else None
    address = row.get("query") or row.get("office_address") or ""
    if not address:
        status = "missing_address"
    elif strongest:
        status = "needs_review"
    elif evaluated:
        status = "unmatched"
    else:
        status = "not_found"
    approximate = any(item["location_accuracy"] in {
        "street_approximate", "industrial_park_approximate",
    } for item in evaluated)
    return {
        "geocode_status": status,
        "search_complete": True,
        "next_stage": None,
        "query_history": [],
        "address_parts": split_address(address),
        "latitude": None,
        "longitude": None,
        "suggested_latitude": suggestion["latitude"] if suggestion else None,
        "suggested_longitude": suggestion["longitude"] if suggestion else None,
        "location_accuracy": suggestion["location_accuracy"] if suggestion else None,
        "precision_class": "potential_exact" if strongest else "approximate" if approximate else "unknown",
        "geocoded_at": None,
        "candidates": evaluated,
    }
