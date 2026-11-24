from __future__ import annotations

import json
import random
import time
import urllib.error
import urllib.parse
import urllib.request
from dataclasses import dataclass
from typing import Any

from craweb.config import Settings
from craweb.models import PxDatabase, PxTable, PxTableMetadata


RETRYABLE_STATUS_CODES = {408, 429, 500, 502, 503, 504}


class PxWebError(RuntimeError):
    """Raised when PXWeb cannot return a valid response."""


@dataclass(frozen=True)
class HttpResponse:
    body: bytes
    content_type: str
    status_code: int

    def json(self) -> Any:
        return json.loads(self.body.decode("utf-8-sig"))


class PxWebClient:
    def __init__(self, settings: Settings | None = None) -> None:
        self.settings = settings or Settings.from_env()
        self._last_request_at = 0.0

    @property
    def api_root(self) -> str:
        language = urllib.parse.quote(self.settings.language, safe="")
        return f"{self.settings.base_url}/{language}"

    #Tạo url an toàn vì database ở web dạng tiếng việt  
    #Sẽ encode để tránh lỗi 
    #url_for("Dân số và lao động", "V02.01.px") => /api/v1/vi/D%C3%A2n%20s%E1%BB%91.../V02.01.px
    def url_for(self, *segments: str) -> str:
        encoded = "/".join(
            urllib.parse.quote(str(segment), safe="") for segment in segments
        )
        return self.api_root if not encoded else f"{self.api_root}/{encoded}"

    #Đảm bảo khoảng thời gian giữa 2 request gửi lên server đảm bảo để ko bị chặn 
    def _respect_rate_limit(self) -> None:
        elapsed = time.monotonic() - self._last_request_at
        remaining = self.settings.min_interval_seconds - elapsed
        if remaining > 0:
            time.sleep(remaining)

    def _request(
        self,
        method: str,
        url: str,
        payload: dict[str, Any] | None = None,
    ) -> HttpResponse:
        body = None
        headers = {
            "Accept": "application/json, text/csv;q=0.9, */*;q=0.1",
            "User-Agent": self.settings.user_agent,
        }
        if payload is not None:
            body = json.dumps(
                payload,
                ensure_ascii=False,
                separators=(",", ":"),
            ).encode("utf-8")
            headers["Content-Type"] = "application/json; charset=utf-8"

        last_error: Exception | None = None
        attempts = self.settings.max_retries + 1
        for attempt in range(attempts):
            self._respect_rate_limit()
            request = urllib.request.Request(
                url,
                data=body,
                headers=headers,
                method=method,
            )
            try:
                with urllib.request.urlopen(
                    request,
                    timeout=self.settings.timeout_seconds,
                ) as response:
                    result = HttpResponse(
                        body=response.read(),
                        content_type=response.headers.get(
                            "Content-Type", "application/octet-stream"
                        ),
                        status_code=response.status,
                    )
                self._last_request_at = time.monotonic()
                return result
            except urllib.error.HTTPError as error:
                self._last_request_at = time.monotonic()
                detail = error.read(500).decode("utf-8", "replace")
                last_error = PxWebError(
                    f"{method} {url} returned HTTP {error.code}: {detail}"
                )
                if error.code not in RETRYABLE_STATUS_CODES:
                    raise last_error from error
                retry_after = error.headers.get("Retry-After")
                if retry_after and retry_after.isdigit():
                    delay = float(retry_after)
                else:
                    delay = min(2**attempt, 30) + random.random()
            except (urllib.error.URLError, TimeoutError, OSError) as error:
                self._last_request_at = time.monotonic()
                last_error = PxWebError(f"{method} {url} failed: {error}")
                delay = min(2**attempt, 30) + random.random()

            if attempt + 1 < attempts:
                time.sleep(delay)

        raise PxWebError(f"request failed after {attempts} attempts: {last_error}")

    def get_json(self, *segments: str) -> Any:
        return self._request("GET", self.url_for(*segments)).json()

    def list_databases(self) -> list[PxDatabase]:
        value = self.get_json()
        if not isinstance(value, list):
            raise PxWebError("database response is not a list")
        return [PxDatabase.from_api(item) for item in value]

    def list_tables(self, database_id: str) -> list[PxTable]:
        value = self.get_json(database_id)
        if not isinstance(value, list):
            raise PxWebError("table response is not a list")
        return [PxTable.from_api(item) for item in value if item.get("type") == "t"]

    def get_metadata(
        self,
        database_id: str,
        table_id: str,
    ) -> PxTableMetadata:
        value = self.get_json(database_id, table_id)
        if not isinstance(value, dict):
            raise PxWebError("metadata response is not an object")
        return PxTableMetadata.from_api(database_id, table_id, value)

    def fetch_data(
        self,
        database_id: str,
        table_id: str,
        payload: dict[str, Any],
    ) -> HttpResponse:
        return self._request(
            "POST",
            self.url_for(database_id, table_id),
            payload,
        )

