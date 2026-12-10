"""
Mục đích:
    Crawl toàn bộ catalog API hoặc một danh sách target WebForms được duyệt.

Luồng xử lý:
    1. Khám phá catalog API hoặc đọc target-file.
    2. Với từng table, lấy metadata từ API/WebForms và tính metadata hash.
    4. Kiểm tra table đã có snapshot hoàn chỉnh với cùng metadata hash chưa.
    5. Nếu đã hoàn thành thì bỏ qua.
    6. Nếu chưa, gọi `craweb fetch --transport api-full` để tải toàn bộ JSON-stat bằng REST API.
    7. Ghi trạng thái thành công/thất bại vào manifest tổng.
    8. Khi chạy lại, tiếp tục từ table chưa hoàn thành.

Logic lõi:
    - Resume dựa trên metadata_hash và manifest của từng table.
    - Một table chỉ được xem là hoàn thành khi:
        + metadata_hash không thay đổi;
        + tất cả batch trả HTTP 200;
        + tất cả file batch vẫn tồn tại.
    - Lỗi một database/table không làm dừng toàn bộ crawler.
    - Có delay giữa các table để tránh tạo tải lớn cho NSO.
    - target-file cho phép crawl database chỉ có trên giao diện WebForms.

Thư viện:
    Standard library:
        - argparse: nhận tham số dòng lệnh.
        - json: đọc manifest.
        - subprocess: gọi command `python -m craweb fetch`.
        - pathlib: xử lý đường dẫn.
        - time: delay giữa các table.
        - sys: lấy đúng Python interpreter hiện tại.

    Project modules:
        - craweb.client: gọi API catalog/metadata.
        - craweb.config: đọc cấu hình môi trường.
        - craweb.storage: slug, hash và lưu manifest atomic.

Input:
    - Danh sách database từ PXWeb hoặc JSON target-file.
    - Tùy chọn lọc database, giới hạn table và kích thước batch.

Output:
    - Raw JSON-stat của từng table.
    - Manifest riêng từng table.
    - Manifest tổng của lần full crawl.

Lưu ý:
    - Luồng mặc định dùng REST API với query rỗng và JSON-stat.
    - Với target chỉ có trên UI, dùng cả metadata và observations qua webform.
    - Hãy chạy --dry-run và --max-tables 1 trước khi crawl full.
"""

from __future__ import annotations

import argparse
import json
import subprocess
import sys
import time
from dataclasses import dataclass
from pathlib import Path
from typing import Any

from craweb.client import PxWebClient
from craweb.config import Settings
from craweb.models import PxTableMetadata
from craweb.storage import SnapshotStore, sha256_json, slugify, utc_stamp
from craweb.webform_client import PxWebFormClient


@dataclass(frozen=True)
class CrawlTarget:
    database: str
    table: str
    title: str
    reference_period: dict[str, Any] | None = None


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(
        description="Crawl toàn bộ dữ liệu PXWeb có resume/checkpoint."
    )

    parser.add_argument(
        "--database",
        action="append",
        help=(
            "Chỉ crawl database được chỉ định. "
            "Có thể truyền nhiều lần. Bỏ qua để crawl tất cả."
        ),
    )
    parser.add_argument(
        "--target-file",
        type=Path,
        help=(
            "JSON chứa danh sách database/table cố định. "
            "Dùng cho nguồn không xuất hiện trong API catalog."
        ),
    )
    parser.add_argument(
        "--metadata-transport",
        choices=("api", "webform"),
        help=(
            "Nguồn metadata. Mặc định dùng webform khi transport=webform, "
            "ngược lại dùng api."
        ),
    )
    parser.add_argument(
        "--max-cells",
        type=int,
        default=50_000,
        help="Số ô tối đa trong mỗi batch.",
    )
    parser.add_argument(
        "--delay",
        type=float,
        default=3.0,
        help="Số giây nghỉ giữa hai table.",
    )
    parser.add_argument(
        "--max-tables",
        type=int,
        help="Giới hạn tổng số table, dùng cho smoke test.",
    )
    parser.add_argument(
        "--dry-run",
        action="store_true",
        help="Chỉ liệt kê table, không tải dữ liệu.",
    )
    parser.add_argument(
        "--no-resume",
        action="store_true",
        help="Tải lại table kể cả khi đã có snapshot hoàn chỉnh.",
    )
    parser.add_argument(
        "--transport",
        choices=("api-full", "api-batch", "webform"),
        default="api-full",
        help=(
            "Cách tải observations. "
            "Mặc định api-full lấy toàn bộ bảng bằng một request."
        ),
    )

    parser.add_argument(
        "--format",
        choices=("json-stat", "json-stat2"),
        default="json-stat",
        help="Định dạng JSON-stat yêu cầu từ PXWeb.",
    )
    return parser


def load_json(path: Path) -> dict[str, Any] | None:
    try:
        value = json.loads(path.read_text(encoding="utf-8-sig"))
    except (OSError, json.JSONDecodeError):
        return None

    return value if isinstance(value, dict) else None


def load_target_file(path: Path) -> list[CrawlTarget]:
    """Đọc và validate danh sách target do người vận hành review."""
    document = load_json(path)
    if document is None:
        raise ValueError(f"target-file không phải JSON object hợp lệ: {path}")
    if document.get("version") != 1:
        raise ValueError("target-file phải có version = 1")

    raw_targets = document.get("targets")
    if not isinstance(raw_targets, list) or not raw_targets:
        raise ValueError("target-file phải có targets là danh sách không rỗng")

    targets: list[CrawlTarget] = []
    seen: set[tuple[str, str]] = set()

    for index, item in enumerate(raw_targets):
        if not isinstance(item, dict):
            raise ValueError(f"targets[{index}] phải là object")

        database = str(item.get("database") or "").strip()
        table = str(item.get("table") or "").strip()
        title = str(item.get("title") or table).strip()
        reference_period = item.get("reference_period")

        if not database or not table or not title:
            raise ValueError(
                f"targets[{index}] thiếu database, table hoặc title"
            )

        if reference_period is not None:
            if not isinstance(reference_period, dict):
                raise ValueError(
                    f"targets[{index}].reference_period phải là object"
                )
            if reference_period.get("mode") != "fixed":
                raise ValueError(
                    f"targets[{index}].reference_period.mode phải là fixed"
                )
            year = reference_period.get("year")
            kind = str(reference_period.get("kind") or "").strip()
            label = str(reference_period.get("label") or "").strip()
            if not isinstance(year, int) or not 1800 <= year <= 2200:
                raise ValueError(
                    f"targets[{index}].reference_period.year không hợp lệ"
                )
            if kind not in {"annual_flow", "stock_as_of"} or not label:
                raise ValueError(
                    f"targets[{index}].reference_period thiếu kind/label hợp lệ"
                )

        key = (database, table)
        if key in seen:
            raise ValueError(
                f"target bị lặp: database={database!r} table={table!r}"
            )

        seen.add(key)
        targets.append(
            CrawlTarget(database, table, title, reference_period)
        )

    return targets


def load_table_metadata(
    database_id: str,
    table_id: str,
    metadata_transport: str,
    api_client: PxWebClient,
    webform_client: PxWebFormClient,
) -> PxTableMetadata:
    if metadata_transport == "webform":
        return webform_client.get_metadata(database_id, table_id)
    return api_client.get_metadata(database_id, table_id)


def resolve_batch_path(path_value: str) -> Path:
    """
    Manifest hiện lưu batch path tương đối với thư mục chạy project.
    Hàm này cũng hỗ trợ absolute path trong tương lai.
    """
    path = Path(path_value)

    if path.is_absolute():
        return path

    return Path.cwd() / path


def find_completed_snapshot(
    settings: Settings,
    database_id: str,
    table_id: str,
    metadata_hash: str,
    reference_period: dict[str, Any] | None,
) -> Path | None:
    """
    Tìm snapshot mới nhất đã hoàn thành và còn đủ file.

    Không chỉ kiểm tra manifest tồn tại, vì chương trình có thể bị interrupt
    sau khi manifest/file được tạo một phần.
    """
    table_root = (
        settings.raw_dir
        / "data"
        / slugify(database_id)
        / slugify(table_id)
    )

    if not table_root.exists():
        return None

    snapshots = sorted(
        (path for path in table_root.iterdir() if path.is_dir()),
        key=lambda path: path.name,
        reverse=True,
    )

    for snapshot in snapshots:
        manifest_path = snapshot / "manifest.json"
        manifest = load_json(manifest_path)

        if manifest is None:
            continue

        if manifest.get("metadata_hash") != metadata_hash:
            continue

        stored_reference = manifest.get("reference_period")
        if reference_period is None:
            if stored_reference is not None:
                continue
        elif not isinstance(stored_reference, dict) or any(
            stored_reference.get(key) != reference_period.get(key)
            for key in ("mode", "year", "kind", "label")
        ):
            continue

        batches = manifest.get("batches")

        if not isinstance(batches, list) or not batches:
            continue

        if manifest.get("batch_count") != len(batches):
            continue

        all_batches_valid = True

        for batch in batches:
            if not isinstance(batch, dict):
                all_batches_valid = False
                break

            if batch.get("status_code") != 200:
                all_batches_valid = False
                break

            path_value = batch.get("path")

            if not isinstance(path_value, str):
                all_batches_valid = False
                break

            if not resolve_batch_path(path_value).is_file():
                all_batches_valid = False
                break

        if all_batches_valid:
            return manifest_path

    return None

def run_table_fetch(
    database_id: str,
    table_id: str,
    max_cells: int,
    transport: str,
    metadata_transport: str,
    response_format: str,
    reference_period: dict[str, Any] | None,
) -> tuple[bool, str]:
    """
    Gọi CLI fetch để crawl một bảng.

    api-full:
        Gửi query rỗng và tải toàn bộ bảng bằng một request.

    api-batch:
        Dùng query planner và chia theo max_cells.

    webform:
        Fallback legacy khi REST API không hoạt động.
    """
    command = [
        sys.executable,
        "-m",
        "craweb",
        "fetch",
        database_id,
        table_id,
        "--transport",
        transport,
        "--metadata-transport",
        metadata_transport,
        "--format",
        response_format,
        "--max-cells",
        str(max_cells),
    ]

    if reference_period is not None:
        command.extend(
            [
                "--reference-year",
                str(reference_period["year"]),
                "--reference-kind",
                str(reference_period["kind"]),
                "--reference-label",
                str(reference_period["label"]),
            ]
        )

    result = subprocess.run(
        command,
        cwd=Path.cwd(),
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
        check=False,
    )

    if result.returncode == 0:
        return True, result.stdout.strip()

    error_message = (
        result.stderr.strip()
        or result.stdout.strip()
    )

    return False, error_message[-2_000:]

def update_summary(manifest: dict[str, Any]) -> None:
    table_results = manifest["tables"]

    manifest["summary"] = {
        "total": len(table_results),
        "success": sum(
            item["status"] == "success"
            for item in table_results
        ),
        "skipped": sum(
            item["status"] == "skipped"
            for item in table_results
        ),
        "failed": sum(
            item["status"] == "failed"
            for item in table_results
        ),
        "dry_run": sum(
            item["status"] == "dry_run"
            for item in table_results
        ),
    }


def main() -> int:
    args = build_parser().parse_args()

    if args.max_cells < 1:
        raise SystemExit("--max-cells phải lớn hơn 0")

    if args.delay < 0:
        raise SystemExit("--delay không được âm")

    if args.target_file is not None and args.database:
        raise SystemExit("không dùng đồng thời --target-file và --database")

    metadata_transport = args.metadata_transport or (
        "webform" if args.transport == "webform" else "api"
    )

    settings = Settings.from_env()
    client = PxWebClient(settings)
    webform_client = PxWebFormClient(settings)
    store = SnapshotStore(settings.raw_dir)

    run_stamp = utc_stamp()
    manifest_path = (
        Path("full-crawl")
        / run_stamp
        / "manifest.json"
    )

    crawl_manifest: dict[str, Any] = {
        "run_stamp": run_stamp,
        "status": "running",
        "configuration": {
            "databases": args.database,
            "target_file": (
                None if args.target_file is None else str(args.target_file)
            ),
            "max_cells": args.max_cells,
            "delay_seconds": args.delay,
            "max_tables": args.max_tables,
            "dry_run": args.dry_run,
            "resume": not args.no_resume,
            "transport": args.transport,
            "metadata_transport": metadata_transport,
            "format": args.format,
        },
        "database_errors": [],
        "tables": [],
        "summary": {},
    }

    store.write_json(manifest_path, crawl_manifest)

    try:
        if args.target_file is not None:
            targets = load_target_file(args.target_file)
        else:
            targets = []
            selected_databases = set(args.database or [])

            for database in client.list_databases():
                if (
                    selected_databases
                    and database.database_id not in selected_databases
                    and database.text not in selected_databases
                ):
                    continue

                try:
                    tables = client.list_tables(database.database_id)
                except Exception as error:
                    print(f"Database error: {database.database_id}: {error}")
                    crawl_manifest["database_errors"].append(
                        {
                            "database": database.database_id,
                            "error": str(error),
                        }
                    )
                    store.write_json(manifest_path, crawl_manifest)
                    continue

                targets.extend(
                    CrawlTarget(
                        database.database_id,
                        table.table_id,
                        table.text,
                        None,
                    )
                    for table in tables
                )

        if args.max_tables is not None:
            targets = targets[: args.max_tables]

        for processed_tables, target in enumerate(targets, start=1):
            print(
                f"[{processed_tables}] {target.database}/"
                f"{target.table}: {target.title}"
            )

            if args.dry_run:
                crawl_manifest["tables"].append(
                    {
                        "database": target.database,
                        "table": target.table,
                        "title": target.title,
                        "status": "dry_run",
                    }
                )
                update_summary(crawl_manifest)
                store.write_json(manifest_path, crawl_manifest)
                continue

            try:
                metadata = load_table_metadata(
                    target.database,
                    target.table,
                    metadata_transport,
                    client,
                    webform_client,
                )
                metadata_hash = sha256_json(metadata.to_dict())
                if (
                    target.reference_period is not None
                    and str(target.reference_period["year"])
                    not in metadata.title
                ):
                    raise ValueError(
                        "reference_period.year không xuất hiện trong "
                        f"tiêu đề PXWeb: {metadata.title!r}"
                    )
            except Exception as error:
                print(f"  Metadata failed: {error}")
                crawl_manifest["tables"].append(
                    {
                        "database": target.database,
                        "table": target.table,
                        "title": target.title,
                        "status": "failed",
                        "stage": "metadata",
                        "error": str(error),
                    }
                )
                update_summary(crawl_manifest)
                store.write_json(manifest_path, crawl_manifest)
                time.sleep(args.delay)
                continue

            if not args.no_resume:
                completed_manifest = find_completed_snapshot(
                    settings,
                    target.database,
                    target.table,
                    metadata_hash,
                    target.reference_period,
                )

                if completed_manifest is not None:
                    print("  Skipped: snapshot đã hoàn thành")
                    crawl_manifest["tables"].append(
                        {
                            "database": target.database,
                            "table": target.table,
                            "title": metadata.title,
                            "status": "skipped",
                            "reason": "completed_snapshot_exists",
                            "manifest": str(completed_manifest),
                        }
                    )
                    update_summary(crawl_manifest)
                    store.write_json(manifest_path, crawl_manifest)
                    continue

            success, detail = run_table_fetch(
                target.database,
                target.table,
                args.max_cells,
                args.transport,
                metadata_transport,
                args.format,
                target.reference_period,
            )

            result = {
                "database": target.database,
                "table": target.table,
                "title": metadata.title,
                "status": "success" if success else "failed",
                "metadata_hash": metadata_hash,
                "total_cells": metadata.total_cells,
            }

            if success:
                print("  Success")
            else:
                print(f"  Failed: {detail}")
                result["stage"] = "fetch"
                result["error"] = detail

            crawl_manifest["tables"].append(result)
            update_summary(crawl_manifest)
            store.write_json(manifest_path, crawl_manifest)
            time.sleep(args.delay)

    except KeyboardInterrupt:
        crawl_manifest["status"] = "interrupted"
        update_summary(crawl_manifest)
        store.write_json(manifest_path, crawl_manifest)

        print("\nĐã interrupt. Có thể chạy lại để resume.")
        return 130

    crawl_manifest["status"] = "completed"
    update_summary(crawl_manifest)
    store.write_json(manifest_path, crawl_manifest)

    print("\nFull crawl completed")
    print(json.dumps(crawl_manifest["summary"], ensure_ascii=False, indent=2))
    print(f"Manifest: {settings.raw_dir / manifest_path}")

    return 0 if crawl_manifest["summary"]["failed"] == 0 else 1


if __name__ == "__main__":
    raise SystemExit(main())
