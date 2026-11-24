"""
Mục đích:
    Chuẩn hóa và kiểm tra response JSON-stat vừa nhận từ PXWeb.

Input:
    - HttpResponse chứa raw bytes.
    - expected_cells tính từ metadata PXWeb.

Output:
    HttpResponse đã loại bỏ trailing NUL và xác minh cấu trúc JSON-stat.

Luồng xử lý:
    1. Loại bỏ NUL byte mà một số exporter PXWeb thêm cuối response.
    2. Decode UTF-8 và parse JSON.
    3. Đọc dimension schema bằng jsonstat_decoder.
    4. Đối chiếu tích kích thước dimensions với metadata.
    5. Kiểm tra dense/sparse value container.
    6. Trả response đã chuẩn hóa.

Logic lõi:
    Dense value phải có đúng expected_cells phần tử.
    Sparse value có thể thiếu key vì các ô null không cần xuất hiện, nhưng mọi
    key phải nằm trong khoảng hợp lệ.

Thư viện:
    - json: Python standard library.
    - collections.abc: kiểm tra Mapping/Sequence.
    - craweb.client: HttpResponse của project.
    - craweb.jsonstat_decoder: parser schema hiện có.

Lưu ý:
    Hỗ trợ cả JSON-stat 1.x {"dataset": {...}} và JSON-stat 2.x.
"""

from __future__ import annotations

import json
from collections.abc import Mapping, Sequence
from typing import Any

from craweb.client import HttpResponse, PxWebError
from craweb.jsonstat_decoder import (
    JsonStatDecodeError,
    parse_schema,
)


def _dataset(document: Mapping[str, Any]) -> Mapping[str, Any]:
    value = document.get("dataset", document)

    if not isinstance(value, Mapping):
        raise PxWebError("JSON-stat dataset must be an object")

    return value


def normalize_json_stat_response(
    response: HttpResponse,
    expected_cells: int,
) -> HttpResponse:
    if expected_cells < 1:
        raise ValueError("expected_cells must be positive")

    body = response.body.rstrip(b"\x00")

    try:
        document = json.loads(body.decode("utf-8-sig"))
    except (UnicodeDecodeError, json.JSONDecodeError) as error:
        raise PxWebError(
            f"PXWeb returned invalid JSON-stat: {error}"
        ) from error

    if not isinstance(document, Mapping):
        raise PxWebError("JSON-stat root must be an object")

    try:
        schema = parse_schema(document)
    except JsonStatDecodeError as error:
        raise PxWebError(
            f"PXWeb returned invalid JSON-stat schema: {error}"
        ) from error

    if schema.total_cells != expected_cells:
        raise PxWebError(
            "JSON-stat dimension cell count does not match metadata: "
            f"{schema.total_cells} != {expected_cells}"
        )

    dataset = _dataset(document)
    values = dataset.get("value")

    if values is None:
        raise PxWebError("JSON-stat response does not contain dataset.value")

    if isinstance(values, Mapping):
        for raw_index in values:
            try:
                index = int(raw_index)
            except (TypeError, ValueError) as error:
                raise PxWebError(
                    f"invalid sparse JSON-stat value index: {raw_index!r}"
                ) from error

            if index < 0 or index >= expected_cells:
                raise PxWebError(
                    "sparse JSON-stat value index is outside dataset: "
                    f"{index} not in [0, {expected_cells})"
                )

    elif (
        isinstance(values, Sequence)
        and not isinstance(values, (str, bytes, bytearray))
    ):
        if len(values) != expected_cells:
            raise PxWebError(
                "JSON-stat value count does not match metadata: "
                f"{len(values)} != {expected_cells}"
            )

    else:
        raise PxWebError(
            "JSON-stat dataset.value must be an array or sparse object"
        )

    return HttpResponse(
        body=body,
        content_type=response.content_type,
        status_code=response.status_code,
    )