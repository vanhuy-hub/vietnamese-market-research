"""
Mục đích:
    Decode toàn bộ raw JSON-stat đã crawl từ PXWeb thành CSV dạng hàng ở tầng
    silver. Mỗi table tạo một file observations.csv và một manifest riêng.

Luồng xử lý:
    1. Quét data/raw/pxweb/data để tìm manifest của từng table.
    2. Nếu một table có nhiều snapshot, chỉ chọn snapshot mới nhất.
    3. Đọc toàn bộ batch trong table manifest theo batch_index.
    4. Kiểm tra schema dimension giữa các batch có thống nhất không.
    5. Giải mã JSON-stat thành từng observation.
    6. Bổ sung thông tin lineage: database, table, snapshot và batch.
    7. Ghi observations.csv theo kiểu atomic write.
    8. Ghi silver manifest gồm row count, checksum và raw manifest nguồn.

Logic lõi:
    JSON-stat lưu value dưới dạng mảng một chiều, nhưng các giá trị thực tế thuộc
    tổ hợp nhiều dimension như:

        Địa phương × Năm × Chỉ tiêu

    `iter_flat_rows()` chuyển vị trí trong mảng value thành một hàng:

        Địa phương__code | Địa phương | Năm | Chỉ tiêu | value

    Nếu một table bị chia thành nhiều batch, script ghép các batch vào cùng một
    CSV nhưng vẫn giữ `source_batch` và `__index` để truy vết.

    Resume dựa trên source_manifest_hash. Nếu raw manifest không thay đổi và
    silver CSV còn tồn tại thì không decode lại.

Thư viện:
    Standard library:
        - argparse: đọc tham số dòng lệnh.
        - csv: ghi CSV.
        - hashlib: tính checksum SHA-256.
        - json: đọc và ghi manifest.
        - os: atomic replace file.
        - pathlib: xử lý đường dẫn.
        - collections: tổng hợp kết quả.

    Project modules:
        - craweb.jsonstat_decoder:
            load_json_stat, parse_schema, iter_flat_rows.
        - craweb.storage:
            sha256_json, slugify, utc_stamp.

Input:
    data/raw/pxweb/data/{database}/{table}/{snapshot}/
        ├── batch_00001.json
        ├── batch_00001.query.json
        └── manifest.json

Output:
    data/silver/pxweb/{database}/{table}/{snapshot}/
        ├── observations.csv
        └── manifest.json

Lưu ý:
    - Mặc định giữ observation có value null để bảo toàn số ô dữ liệu.
    - Dùng --drop-nulls nếu không muốn ghi các hàng thiếu value.
    - CSV dùng UTF-8 BOM để Excel hiển thị đúng tiếng Việt.
    - Không xóa hoặc sửa dữ liệu raw.
"""

from __future__ import annotations

import argparse
import csv
import hashlib
import json
import os
from collections import Counter
from pathlib import Path
from typing import Any

from craweb.jsonstat_decoder import (
    iter_flat_rows,
    load_json_stat,
    parse_schema,
)
from craweb.storage import sha256_json, slugify, utc_stamp


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(
        description="Decode toàn bộ PXWeb JSON-stat sang silver CSV."
    )

    parser.add_argument(
        "--raw-root",
        type=Path,
        default=Path("data/raw/pxweb/data"),
        help="Thư mục chứa raw snapshots.",
    )

    parser.add_argument(
        "--silver-root",
        type=Path,
        default=Path("data/silver/pxweb"),
        help="Thư mục output tầng silver.",
    )

    parser.add_argument(
        "--database",
        action="append",
        help=(
            "Chỉ decode database được chọn. "
            "Có thể truyền tham số nhiều lần."
        ),
    )

    parser.add_argument(
        "--drop-nulls",
        action="store_true",
        help="Không ghi observation có value null.",
    )

    parser.add_argument(
        "--overwrite",
        action="store_true",
        help="Decode lại kể cả khi silver snapshot đã tồn tại.",
    )

    return parser


def read_json(path: Path) -> dict[str, Any]:
    """Đọc một JSON object và báo lỗi nếu cấu trúc không hợp lệ."""

    document = json.loads(path.read_text(encoding="utf-8-sig"))

    if not isinstance(document, dict):
        raise ValueError(f"JSON root phải là object: {path}")

    return document


def atomic_write_json(
    path: Path,
    document: dict[str, Any],
) -> None:
    """
    Ghi JSON qua temporary file.

    os.replace chỉ thay file chính sau khi temporary file đã ghi hoàn chỉnh,
    tránh manifest bị dở nếu chương trình bị interrupt.
    """

    path.parent.mkdir(parents=True, exist_ok=True)

    temporary = path.with_suffix(path.suffix + ".tmp")
    temporary.write_text(
        json.dumps(
            document,
            ensure_ascii=False,
            indent=2,
            sort_keys=True,
        ),
        encoding="utf-8",
    )

    os.replace(temporary, path)


def sha256_file(path: Path) -> str:
    """Tính SHA-256 mà không cần đọc toàn bộ file vào RAM."""

    digest = hashlib.sha256()

    with path.open("rb") as handle:
        while chunk := handle.read(1024 * 1024):
            digest.update(chunk)

    return digest.hexdigest()


def resolve_batch_path(path_value: str) -> Path:
    """
    Resolve đường dẫn batch trong raw manifest.

    Manifest hiện có thể lưu đường dẫn tương đối với project root.
    """

    path = Path(path_value)

    if path.is_absolute():
        return path

    return Path.cwd() / path


def discover_latest_manifests(
    raw_root: Path,
) -> list[Path]:
    """
    Tìm snapshot mới nhất của mỗi cặp database/table.

    Timestamp snapshot có định dạng YYYYMMDDTHHMMSS+0700 nên có thể sắp xếp
    bằng tên thư mục.
    """

    latest: dict[tuple[str, str], Path] = {}

    for manifest_path in raw_root.glob("*/*/*/manifest.json"):
        try:
            manifest = read_json(manifest_path)

            database = str(manifest["database"])
            table = str(manifest["table"])
        except (OSError, ValueError, KeyError, json.JSONDecodeError):
            continue

        key = (database, table)
        current = latest.get(key)

        if (
            current is None
            or manifest_path.parent.name > current.parent.name
        ):
            latest[key] = manifest_path

    return sorted(
        latest.values(),
        key=lambda path: str(path),
    )


def silver_is_current(
    silver_manifest_path: Path,
    csv_path: Path,
    source_manifest_hash: str,
) -> bool:
    """Kiểm tra silver output đã được tạo từ đúng raw manifest chưa."""

    if not silver_manifest_path.is_file() or not csv_path.is_file():
        return False

    try:
        manifest = read_json(silver_manifest_path)
    except (OSError, ValueError, json.JSONDecodeError):
        return False

    return (
        manifest.get("status") == "completed"
        and manifest.get("source_manifest_hash")
        == source_manifest_hash
    )


def inspect_batches(
    raw_manifest: dict[str, Any],
) -> tuple[
    list[tuple[dict[str, Any], Path, dict[str, Any]]],
    tuple[str, ...],
    bool,
]:
    """
    Đọc và kiểm tra schema của tất cả batch trước khi ghi CSV.

    Việc kiểm tra trước giúp không tạo CSV dở nếu batch thứ hai có schema khác
    batch thứ nhất.
    """

    raw_batches = raw_manifest.get("batches")

    if not isinstance(raw_batches, list) or not raw_batches:
        raise ValueError("Table manifest không có batches")

    prepared_batches: list[
        tuple[dict[str, Any], Path, dict[str, Any]]
    ] = []

    expected_dimension_ids: tuple[str, ...] | None = None
    has_status = False

    sorted_batches = sorted(
        raw_batches,
        key=lambda batch: int(batch["batch_index"]),
    )

    for batch in sorted_batches:
        if batch.get("status_code") != 200:
            raise ValueError(
                f"Batch {batch.get('batch_index')} không thành công"
            )

        batch_path = resolve_batch_path(str(batch["path"]))

        if not batch_path.is_file():
            raise FileNotFoundError(
                f"Không tìm thấy batch: {batch_path}"
            )

        document = load_json_stat(batch_path)
        schema = parse_schema(document)

        dimension_ids = tuple(
            dimension.dimension_id
            for dimension in schema.dimensions
        )

        if expected_dimension_ids is None:
            expected_dimension_ids = dimension_ids
        elif expected_dimension_ids != dimension_ids:
            raise ValueError(
                "Các batch có dimension không giống nhau: "
                f"{expected_dimension_ids} != {dimension_ids}"
            )

        dataset = document.get("dataset", document)

        if isinstance(dataset, dict) and dataset.get("status") is not None:
            has_status = True

        prepared_batches.append(
            (batch, batch_path, document)
        )

    if expected_dimension_ids is None:
        raise ValueError("Không tìm thấy schema dimension")

    return (
        prepared_batches,
        expected_dimension_ids,
        has_status,
    )


def decode_table(
    raw_manifest_path: Path,
    silver_root: Path,
    *,
    include_nulls: bool,
    overwrite: bool,
) -> tuple[str, dict[str, Any]]:
    """
    Decode một table snapshot thành một CSV duy nhất.

    Trả về:
        ("success", manifest) nếu decode mới.
        ("skipped", manifest) nếu silver hiện tại vẫn hợp lệ.
    """

    raw_manifest = read_json(raw_manifest_path)

    database = str(raw_manifest["database"])
    table = str(raw_manifest["table"])
    snapshot = raw_manifest_path.parent.name

    source_manifest_hash = sha256_json(raw_manifest)

    output_directory = (
        silver_root
        / slugify(database)
        / slugify(table)
        / snapshot
    )

    csv_path = output_directory / "observations.csv"
    silver_manifest_path = output_directory / "manifest.json"

    if (
        not overwrite
        and silver_is_current(
            silver_manifest_path,
            csv_path,
            source_manifest_hash,
        )
    ):
        return "skipped", read_json(silver_manifest_path)

    (
        prepared_batches,
        dimension_ids,
        has_status,
    ) = inspect_batches(raw_manifest)

    fieldnames = [
        "source_database",
        "source_table",
        "source_snapshot",
        "source_batch",
        "__index",
    ]

    for dimension_id in dimension_ids:
        fieldnames.extend(
            [
                f"{dimension_id}__code",
                dimension_id,
            ]
        )

    fieldnames.append("value")

    if has_status:
        fieldnames.append("status")

    output_directory.mkdir(parents=True, exist_ok=True)

    temporary_csv = csv_path.with_suffix(".csv.tmp")

    row_count = 0
    expected_cells = sum(
        int(batch["cell_count"])
        for batch, _, _ in prepared_batches
    )

    try:
        with temporary_csv.open(
            "w",
            encoding="utf-8-sig",
            newline="",
        ) as handle:
            writer = csv.DictWriter(
                handle,
                fieldnames=fieldnames,
                extrasaction="raise",
            )

            writer.writeheader()

            for batch, _, document in prepared_batches:
                batch_index = int(batch["batch_index"])

                rows = iter_flat_rows(
                    document,
                    include_nulls=include_nulls,
                    include_codes=True,
                    include_index=True,
                )

                for decoded_row in rows:
                    output_row: dict[str, Any] = {
                        "source_database": database,
                        "source_table": table,
                        "source_snapshot": snapshot,
                        "source_batch": batch_index,
                    }

                    output_row.update(decoded_row)

                    if has_status:
                        output_row.setdefault("status", None)

                    writer.writerow(output_row)
                    row_count += 1

        # Khi giữ null, số hàng phải bằng tổng số cells trong query.
        if include_nulls and row_count != expected_cells:
            raise ValueError(
                f"Row count {row_count} != expected cells "
                f"{expected_cells}"
            )

        os.replace(temporary_csv, csv_path)

    except Exception:
        if temporary_csv.exists():
            temporary_csv.unlink()

        raise

    silver_manifest: dict[str, Any] = {
        "status": "completed",
        "decoded_at": utc_stamp(),
        "database": database,
        "table": table,
        "title": raw_manifest.get("title"),
        "source_snapshot": snapshot,
        "source_manifest": str(raw_manifest_path),
        "source_manifest_hash": source_manifest_hash,
        "source_metadata_hash": raw_manifest.get("metadata_hash"),
        "batch_count": len(prepared_batches),
        "expected_cells": expected_cells,
        "row_count": row_count,
        "include_nulls": include_nulls,
        "dimensions": list(dimension_ids),
        "output": str(csv_path),
        "output_sha256": sha256_file(csv_path),
    }

    reference_period = raw_manifest.get("reference_period")
    if reference_period is not None:
        silver_manifest["reference_period"] = reference_period

    atomic_write_json(
        silver_manifest_path,
        silver_manifest,
    )

    return "success", silver_manifest


def main() -> int:
    args = build_parser().parse_args()

    selected_databases = set(args.database or [])

    raw_manifests = discover_latest_manifests(args.raw_root)

    results: list[dict[str, Any]] = []
    counters: Counter[str] = Counter()

    run_stamp = utc_stamp()

    for index, raw_manifest_path in enumerate(
        raw_manifests,
        start=1,
    ):
        try:
            raw_manifest = read_json(raw_manifest_path)
            database = str(raw_manifest["database"])
            table = str(raw_manifest["table"])
        except Exception as error:
            counters["failed"] += 1

            results.append(
                {
                    "source_manifest": str(raw_manifest_path),
                    "status": "failed",
                    "error": str(error),
                }
            )
            continue

        if selected_databases and database not in selected_databases:
            continue

        print(
            f"[{index}/{len(raw_manifests)}] "
            f"{database} / {table}"
        )

        try:
            status, silver_manifest = decode_table(
                raw_manifest_path,
                args.silver_root,
                include_nulls=not args.drop_nulls,
                overwrite=args.overwrite,
            )

            counters[status] += 1

            results.append(
                {
                    "database": database,
                    "table": table,
                    "status": status,
                    "rows": silver_manifest.get("row_count"),
                    "output": silver_manifest.get("output"),
                }
            )

            print(
                f"    {status}: "
                f"{silver_manifest.get('row_count')} rows"
            )

        except Exception as error:
            counters["failed"] += 1

            results.append(
                {
                    "database": database,
                    "table": table,
                    "status": "failed",
                    "source_manifest": str(raw_manifest_path),
                    "error": str(error),
                }
            )

            print(f"    failed: {error}")

    run_manifest = {
        "run_stamp": run_stamp,
        "status": (
            "completed"
            if counters["failed"] == 0
            else "completed_with_errors"
        ),
        "configuration": {
            "raw_root": str(args.raw_root),
            "silver_root": str(args.silver_root),
            "databases": args.database,
            "include_nulls": not args.drop_nulls,
            "overwrite": args.overwrite,
        },
        "summary": dict(counters),
        "tables": results,
    }

    run_manifest_path = (
        args.silver_root
        / "_runs"
        / run_stamp
        / "manifest.json"
    )

    atomic_write_json(
        run_manifest_path,
        run_manifest,
    )

    print("\nDecode completed")
    print(
        json.dumps(
            dict(counters),
            ensure_ascii=False,
            indent=2,
        )
    )
    print(f"Manifest: {run_manifest_path}")

    return 0 if counters["failed"] == 0 else 1


if __name__ == "__main__":
    raise SystemExit(main())
