"""
Mục đích:
    Client HTTP cho VIETMAP Geocode v4, Autocomplete v4 và Place v4.
    Không ghi file, không import DB và không tự xác minh vị trí doanh nghiệp.

Luồng xử lý:
    1. Đọc services API key từ VIETMAP_API_KEY hoặc tham số constructor.
    2. Gọi search/autocomplete lấy danh sách ref_id, chưa có tọa độ.
    3. Chỉ caller quyết định ref_id nào cần gọi detail để lấy lat/lng.
    4. Chuẩn hóa kết quả, trả metadata nguồn để đối chiếu và review.

Logic lõi:
    Giãn cách mọi request; đếm lượt thử theo endpoint trước khi gửi. Dừng
    khi hết budget, sai key, rate limit hoặc quota. Không tự retry để tránh
    nhân số giao dịch và không chuyển 401/423/429 thành kết quả rỗng.
    Giữ nguyên ref_id gồm tiền tố; không suy ra độ chính xác từ số lẻ
    tọa độ, thứ tự kết quả, hoặc trường distance (khoảng cách đến focus).

Input/Output:
    Input: chuỗi tìm kiếm, focus (lat,lng), display_type; detail nhận refid.
    Output: list/dict gồm name, address, lat, lon, refid, raw_data và nguồn;
    tọa độ ở bước tìm kiếm là None. Vị trí chưa được xác minh.

Thư viện:
    Chỉ standard library: urllib, json, os, time, math, datetime.

Lưu ý:
    Budget cục bộ chỉ áp dụng nếu caller truyền giới hạn, không phải quota tài khoản.
    Trial giới hạn search và place 500 lượt/ngày; kiểm tra Console trước
    khi chạy, không đổi key để vượt quota. Điều khoản lưu tọa độ dài hạn
    và hiển thị trên bản đồ khác phải được xác nhận với nhà cung cấp.
    Không log URL query, API key, hay response lỗi nguyên văn.
    Tài liệu:
      https://maps.vietmap.vn/docs/map-api/geocode-version/geocode-v4/
      https://maps.vietmap.vn/docs/map-api/autocomplete-version/autocomplete-v4/
      https://maps.vietmap.vn/docs/map-api/place-v4/
      https://maps.vietmap.vn/docs/map-api/errors/
      https://maps.vietmap.vn/docs/map-api/console/usage-limitation/
"""

from __future__ import annotations

import json
import math
import os
import time
from datetime import datetime, timezone
from typing import Any, Callable
from urllib.error import HTTPError, URLError
from urllib.parse import urlencode
from urllib.request import HTTPRedirectHandler, Request, build_opener


BASE_URL = "https://maps.vietmap.vn/api"
ENDPOINTS = {
    "search": "/search/v4",
    "autocomplete": "/autocomplete/v4",
    "place": "/place/v4",
}
LAYERS = {"POI", "ADDRESS", "VILLAGE", "WARD", "DIST", "CITY", "STREET"}
MAX_RESPONSE_BYTES = 2 * 1024 * 1024


class VietmapRequestError(RuntimeError):
    """Lỗi HTTP, mạng hoặc cấu trúc response; không phải kết quả rỗng."""

    def __init__(self, message: str, *, endpoint: str, status: int | None = None):
        super().__init__(message)
        self.endpoint = endpoint
        self.status = status


class VietmapStopError(VietmapRequestError):
    """Cần dừng batch và lưu checkpoint trước khi tiếp tục."""


class _NoRedirect(HTTPRedirectHandler):
    """Không chuyển request có services key sang bất kỳ URL khác."""

    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


def _text(value: Any) -> str:
    return value.strip() if isinstance(value, str) else ""


def _coordinate(value: Any, low: float, high: float) -> float:
    if isinstance(value, bool) or not isinstance(value, (str, int, float)):
        raise ValueError("invalid coordinate")
    number = float(value)
    if not math.isfinite(number) or not low <= number <= high:
        raise ValueError("invalid coordinate")
    return number


def _redact_payload(value: Any, secret: str) -> Any:
    """Không để key bị phản chiếu trong metadata lưu về sau."""
    if isinstance(value, str):
        return value.replace(secret, "[REDACTED]")
    if isinstance(value, list):
        return [_redact_payload(item, secret) for item in value]
    if isinstance(value, dict):
        return {
            str(key).replace(secret, "[REDACTED]"): _redact_payload(item, secret)
            for key, item in value.items()
            if str(key).lower() not in {"apikey", "api_key", "authorization"}
        }
    return value


class VietmapV4Client:
    """Client tuần tự; dùng một instance cho một batch để giữ pace/budget."""

    def __init__(
        self,
        api_key: str | None = None,
        *,
        delay_seconds: float = 1.0,
        max_search_requests: int | None = None,
        max_place_requests: int | None = None,
        max_autocomplete_requests: int | None = None,
        timeout: float = 20.0,
        before_request: Callable[[str], None] | None = None,
    ):
        key = api_key if api_key is not None else os.getenv("VIETMAP_API_KEY", "")
        self._api_key = key.strip()
        if not self._api_key:
            raise VietmapStopError(
                "Thiếu VIETMAP_API_KEY (services key).", endpoint="config"
            )
        if not math.isfinite(delay_seconds) or delay_seconds < 1.0:
            raise ValueError("delay_seconds phải >= 1 giây.")
        if not math.isfinite(timeout) or timeout <= 0:
            raise ValueError("timeout phải lớn hơn 0.")
        self._delay = delay_seconds
        self._timeout = timeout
        self._before_request = before_request
        self._limits = {
            "search": max_search_requests,
            "place": max_place_requests,
            "autocomplete": max_autocomplete_requests,
        }
        for limit in self._limits.values():
            if limit is not None and (isinstance(limit, bool) or not isinstance(limit, int) or limit < 0):
                raise ValueError("Budget endpoint phải là None hoặc số nguyên không âm.")
        self._counts = dict.fromkeys(ENDPOINTS, 0)
        self._last_request: float | None = None
        self._stop_error: VietmapStopError | None = None
        self._opener = build_opener(_NoRedirect())

    @property
    def counts(self) -> dict[str, int]:
        """Số lượt đã thử, kể cả HTTP lỗi hoặc timeout."""
        return dict(self._counts)

    def _stop(self, endpoint: str, message: str, status: int | None = None) -> None:
        self._stop_error = VietmapStopError(message, endpoint=endpoint, status=status)
        raise self._stop_error from None

    def _request(self, endpoint: str, params: dict[str, Any]) -> Any:
        if self._stop_error is not None:
            self._stop(
                self._stop_error.endpoint,
                str(self._stop_error),
                self._stop_error.status,
            )
        if self._limits[endpoint] is not None and self._counts[endpoint] >= self._limits[endpoint]:
            self._stop(endpoint, f"Đã đạt giới hạn {self._limits[endpoint]} request trong lần chạy; đây là giới hạn script, không phải quota API.")
        if self._last_request is not None:
            remaining = self._delay - (time.monotonic() - self._last_request)
            if remaining > 0:
                time.sleep(remaining)

        url = BASE_URL + ENDPOINTS[endpoint] + "?" + urlencode(
            {"apikey": self._api_key, **params}
        )
        request = Request(
            url,
            headers={
                "Accept": "application/json",
                "User-Agent": "MarketResearchingWebsite/1.0",
            },
            method="GET",
        )
        # Caller có thể ghi thống kê lượt thử và giữ khoảng cách qua các lần chạy.
        if self._before_request is not None:
            self._before_request(endpoint)
        self._counts[endpoint] += 1
        self._last_request = time.monotonic()
        try:
            with self._opener.open(request, timeout=self._timeout) as response:
                if response.status != 200:
                    raise VietmapRequestError(
                        f"VIETMAP {endpoint}: HTTP {response.status}.",
                        endpoint=endpoint,
                        status=response.status,
                    )
                raw = response.read(MAX_RESPONSE_BYTES + 1)
        except HTTPError as exc:
            status = exc.code
            exc.close()
            if status in {401, 403}:
                self._stop(endpoint, f"VIETMAP {status}: key hoặc quyền truy cập không hợp lệ.", status)
            if status == 423:
                self._stop(
                    endpoint,
                    "VIETMAP 423: hết quota, API chưa bật hoặc sai loại key. Kiểm tra Console.",
                    status,
                )
            if status == 429:
                self._stop(endpoint, "VIETMAP 429: rate limit, dừng batch và chờ.", status)
            raise VietmapRequestError(
                f"VIETMAP {endpoint}: HTTP {status}.", endpoint=endpoint, status=status
            ) from None
        except (TimeoutError, URLError, OSError):
            # Exception gốc có thể chứa URL kèm key; tuyệt đối không nối chuỗi.
            raise VietmapRequestError(
                f"VIETMAP {endpoint}: mạng hoặc timeout.", endpoint=endpoint
            ) from None
        if len(raw) > MAX_RESPONSE_BYTES:
            raise VietmapRequestError(
                f"VIETMAP {endpoint}: response quá lớn.", endpoint=endpoint
            )
        try:
            result = json.loads(raw)
        except (ValueError, UnicodeError):
            raise VietmapRequestError(
                f"VIETMAP {endpoint}: response không phải JSON hợp lệ.", endpoint=endpoint
            ) from None
        return _redact_payload(result, self._api_key)

    @staticmethod
    def _search_params(
        query: str,
        focus: str | tuple[float, float] | None,
        display_type: int | None,
        layers: str | None,
    ) -> dict[str, Any]:
        if not isinstance(query, str) or len(query.strip()) < 2:
            raise ValueError("Câu tìm kiếm phải có ít nhất 2 ký tự.")
        params: dict[str, Any] = {"text": query.strip()}
        if display_type is not None:
            if isinstance(display_type, bool) or display_type not in {1, 2, 3, 5, 6}:
                raise ValueError("display_type phải là 1, 2, 3, 5 hoặc 6.")
            params["display_type"] = display_type
        if focus is not None:
            parts = focus.split(",") if isinstance(focus, str) else focus
            if len(parts) != 2:
                raise ValueError("focus phải có dạng lat,lng.")
            lat = _coordinate(parts[0], -90, 90)
            lon = _coordinate(parts[1], -180, 180)
            params["focus"] = f"{lat},{lon}"
        if layers is not None:
            if layers not in LAYERS:
                raise ValueError("layers không nằm trong loại đối tượng hỗ trợ.")
            params["layers"] = layers
        return params

    @staticmethod
    def _normalize(row: dict[str, Any], *, endpoint: str, refid: str) -> dict[str, Any]:
        # address của search chỉ gồm đơn vị hành chính, address của place
        # chỉ gồm số nhà/đường. display là trường địa chỉ đầy đủ.
        address = _text(row.get("display"))
        if not address:
            raise VietmapRequestError(
                f"VIETMAP {endpoint}: thiếu địa chỉ display.", endpoint=endpoint
            )
        lat = lon = None
        if endpoint == "place":
            try:
                lat = _coordinate(row.get("lat"), -90, 90)
                lon = _coordinate(row.get("lng"), -180, 180)
            except (ValueError, OverflowError):
                raise VietmapRequestError(
                    "VIETMAP place: thiếu hoặc sai tọa độ.", endpoint=endpoint
                ) from None
        return {
            "name": _text(row.get("name")),
            "address": address,
            "lat": lat,
            "lon": lon,
            "refid": refid,
            "source": "vietmap_v4",
            "source_url": BASE_URL + ENDPOINTS[endpoint],
            "endpoint": endpoint,
            "fetched_at": datetime.now(timezone.utc).isoformat(),
            "precision_hint": None,
            "raw_data": row,
        }

    def _search(
        self,
        endpoint: str,
        query: str,
        *,
        focus: str | tuple[float, float] | None,
        display_type: int | None,
        layers: str | None,
    ) -> list[dict[str, Any]]:
        data = self._request(
            endpoint, self._search_params(query, focus, display_type, layers)
        )
        if not isinstance(data, list) or len(data) > 10:
            raise VietmapRequestError(
                f"VIETMAP {endpoint}: cấu trúc danh sách không hợp lệ.",
                endpoint=endpoint,
            )
        results = []
        for row in data:
            if not isinstance(row, dict):
                raise VietmapRequestError(
                    f"VIETMAP {endpoint}: phần tử không phải object.",
                    endpoint=endpoint,
                )
            refid = _text(row.get("ref_id"))
            if not refid.startswith(("geocode:", "auto:")) or refid.endswith(":"):
                raise VietmapRequestError(
                    f"VIETMAP {endpoint}: ref_id không hợp lệ.", endpoint=endpoint
                )
            results.append(self._normalize(row, endpoint=endpoint, refid=refid))
        return results

    def search(
        self,
        query: str,
        *,
        focus: str | tuple[float, float] | None = None,
        display_type: int | None = 5,
        layers: str | None = None,
    ) -> list[dict[str, Any]]:
        """Geocode v4: phù hợp địa chỉ đầy đủ; chưa trả tọa độ."""
        return self._search(
            "search", query, focus=focus, display_type=display_type, layers=layers
        )

    def autocomplete(
        self,
        query: str,
        *,
        focus: str | tuple[float, float] | None = None,
        display_type: int | None = 5,
        layers: str | None = None,
    ) -> list[dict[str, Any]]:
        """Autocomplete v4: gợi ý tên/địa điểm hoặc địa chỉ chưa đầy đủ."""
        return self._search(
            "autocomplete", query, focus=focus, display_type=display_type, layers=layers
        )

    def detail(self, refid: str) -> dict[str, Any]:
        """Place v4: truyền nguyên ref_id; trả tọa độ ứng viên, không xác minh."""
        if (
            not isinstance(refid, str)
            or refid != refid.strip()
            or not refid.startswith(("geocode:", "auto:"))
            or refid.endswith(":")
        ):
            raise ValueError("refid phải là ref_id nguyên bản từ search/autocomplete.")
        row = self._request("place", {"refid": refid})
        if not isinstance(row, dict):
            raise VietmapRequestError(
                "VIETMAP place: response không phải object.", endpoint="place"
            )
        return self._normalize(row, endpoint="place", refid=refid)

