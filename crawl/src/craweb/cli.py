"""
Mục đích:
    Cung cấp CLI khám phá metadata, lập batch và tải snapshot Raw PXWeb.

Input/Output:
    Nhận database, table, transport và metadata transport từ terminal; trả JSON
    mô tả metadata/kế hoạch hoặc ghi raw response kèm manifest có checksum.

Logic lõi:
    Observation transport và metadata transport được tách riêng. Nhờ đó bảng
    chỉ có trên giao diện WebForms vẫn được crawl mà không cần REST metadata.

Thư viện:
    Python standard library cùng các module nội bộ craweb; không thêm dependency.

Lưu ý:
    `fetch --transport webform` mặc định dùng metadata WebForms. Các transport
    API vẫn mặc định dùng metadata API để giữ tương thích với lệnh cũ.
"""

from __future__ import annotations

import argparse
import json
import sys
from pathlib import Path

from craweb.client import PxWebClient, PxWebError
from craweb.config import Settings
from craweb.discovery import discover_catalog
from craweb.jsonstat_response import normalize_json_stat_response
from craweb.models import PxTableMetadata
from craweb.query_planner import QueryBatch, plan_all_values
from craweb.storage import SnapshotStore, sha256_json, slugify, utc_stamp
from craweb.webform_client import PxWebFormClient

# CLI tương tác người dùng:
# craweb catalog
# craweb catalog --database "Dân số và lao động"
# craweb catalog --database "Dân số và lao động" --with-metadata


def _parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(
        prog="craweb",
        description="Versioned PXWeb ingestion CLI",
    )
    subparsers = parser.add_subparsers(dest="command", required=True)

    catalog = subparsers.add_parser("catalog", help="discover databases and tables")
    catalog.add_argument("--database")
    catalog.add_argument("--with-metadata", action="store_true")

    metadata = subparsers.add_parser("metadata", help="show one table metadata")
    metadata.add_argument("database")
    metadata.add_argument("table")
    metadata.add_argument(
        "--metadata-transport",
        choices=("api", "webform"),
        default="api",
    )

    plan = subparsers.add_parser("plan", help="plan all-value POST batches")
    plan.add_argument("database")
    plan.add_argument("table")
    plan.add_argument("--max-cells", type=int)
    plan.add_argument("--format", default="json-stat2")
    plan.add_argument(
        "--metadata-transport",
        choices=("api", "webform"),
        default="api",
    )

    fetch = subparsers.add_parser("fetch", help="fetch every value from a table")
    fetch.add_argument("database")
    fetch.add_argument("table")
    fetch.add_argument("--max-cells", type=int)
    fetch.add_argument("--format", default="json-stat")
    fetch.add_argument(
        "--metadata-transport",
        choices=("api", "webform"),
        help=(
            "Nguồn metadata. Mặc định là webform khi observation transport "
            "là webform, ngược lại dùng api."
        ),
    )
    fetch.add_argument("--reference-year", type=int)
    fetch.add_argument(
        "--reference-kind",
        choices=("annual_flow", "stock_as_of"),
    )
    fetch.add_argument("--reference-label")
    fetch.add_argument(
        "--transport",
        choices=(
            "api-full",
            "api-batch",
            "api",
            "webform",
        ),
        default="api-full",
        help=(
            "api-full gửi query rỗng để lấy toàn bộ bảng; "
            "api-batch chia theo max-cells; "
            "api là alias cũ của api-batch; "
            "webform chỉ dùng làm fallback."
        ),
    )

    return parser


def _extension(content_type: str, response_format: str) -> str:
    lowered = content_type.lower()
    if "csv" in lowered or "csv" in response_format.lower():
        return ".csv"
    if "json" in lowered or "json" in response_format.lower():
        return ".json"
    return ".bin"


def _load_metadata(
    database: str,
    table: str,
    metadata_transport: str,
    api_client: PxWebClient,
    webform_client: PxWebFormClient,
) -> PxTableMetadata:
    if metadata_transport == "webform":
        return webform_client.get_metadata(database, table)
    return api_client.get_metadata(database, table)


def _run_fetch(
    args: argparse.Namespace,
    settings: Settings,
) -> dict:
    client = PxWebClient(settings)
    webform_client = PxWebFormClient(settings)
    store = SnapshotStore(settings.raw_dir)

    transport = (
        "api-batch"
        if args.transport == "api"
        else args.transport
    )

    metadata_transport = args.metadata_transport or (
        "webform" if transport == "webform" else "api"
    )
    metadata = _load_metadata(
        args.database,
        args.table,
        metadata_transport,
        client,
        webform_client,
    )

    reference_values = (
        args.reference_year,
        args.reference_kind,
        args.reference_label,
    )
    if any(value is not None for value in reference_values):
        if not all(value is not None for value in reference_values):
            raise ValueError(
                "reference year, kind và label phải được truyền cùng nhau"
            )
        if not 1800 <= args.reference_year <= 2200:
            raise ValueError("reference year phải nằm trong 1800-2200")
        if str(args.reference_year) not in metadata.title:
            raise ValueError(
                "reference year không xuất hiện trong tiêu đề PXWeb"
            )

    if transport == "api-full":
        selections = {
            dimension.code: dimension.values
            for dimension in metadata.dimensions
        }

        batches = [
            QueryBatch(
                index=1,
                selections=selections,
                cell_count=metadata.total_cells,
            )
        ]
    else:
        batches = plan_all_values(
            metadata,
            max_cells=args.max_cells or settings.max_cells,
        )

    run_stamp = utc_stamp()

    relative_root = (
        Path("data")
        / slugify(args.database)
        / slugify(args.table)
        / run_stamp
    )

    results: list[dict] = []

    for batch in batches:
        if transport == "api-full":
            payload = {
                "query": [],
                "response": {
                    "format": args.format,
                },
            }

            response = client.fetch_data(
                args.database,
                args.table,
                payload,
            )

        else:
            payload = batch.payload(args.format)

            if transport == "webform":
                response = webform_client.fetch_data(
                    args.database,
                    args.table,
                    metadata,
                    batch.selections,
                    args.format,
                )
            else:
                response = client.fetch_data(
                    args.database,
                    args.table,
                    payload,
                )

        if "json" in args.format.lower():
            response = normalize_json_stat_response(
                response,
                batch.cell_count,
            )

        suffix = _extension(
            response.content_type,
            args.format,
        )

        filename = f"batch_{batch.index:05d}{suffix}"

        path = store.write_bytes(
            relative_root / filename,
            response.body,
        )

        store.write_json(
            relative_root
            / f"batch_{batch.index:05d}.query.json",
            payload,
        )

        results.append(
            {
                "batch_index": batch.index,
                "cell_count": batch.cell_count,
                "query_hash": sha256_json(payload),
                "status_code": response.status_code,
                "content_type": response.content_type,
                "path": str(path),
            }
        )

        print(
            f"fetched batch {batch.index}/{len(batches)} "
            f"({batch.cell_count} cells, transport={transport})",
            file=sys.stderr,
        )

    response_format = args.format

    if (
        transport == "webform"
        and "json" in args.format.lower()
    ):
        response_format = "json-stat"

    manifest = {
        "run_stamp": run_stamp,
        "database": args.database,
        "table": args.table,
        "title": metadata.title,
        "response_format": response_format,
        "transport": transport,
        "metadata_transport": metadata_transport,
        "query_mode": (
            "full"
            if transport == "api-full"
            else "batched"
        ),
        "metadata_hash": sha256_json(
            metadata.to_dict()
        ),
        "total_cells": metadata.total_cells,
        "batch_count": len(batches),
        "batches": results,
    }

    if args.reference_year is not None:
        manifest["reference_period"] = {
            "mode": "fixed",
            "year": args.reference_year,
            "kind": args.reference_kind,
            "label": args.reference_label,
            "source": "reviewed_target_and_table_title",
        }

    store.write_json(
        relative_root / "manifest.json",
        manifest,
    )

    return manifest


def main(argv: list[str] | None = None) -> int:
    args = _parser().parse_args(argv)
    settings = Settings.from_env()
    client = PxWebClient(settings)
    webform_client = PxWebFormClient(settings)
    store = SnapshotStore(settings.raw_dir)

    try:   
        #chia trường hợp khi khi đổi tham số trong cli 

        if args.command == "catalog":#trả về catalog all / bảng trong 1 db 
             
            result = discover_catalog(
                client,
                store,
                database_filter=args.database,
                with_metadata=args.with_metadata,
                progress=lambda message: print(message, file=sys.stderr),
            )


        elif args.command == "metadata":#trả về metadata bảng x trong csdl y
            result = _load_metadata(
                args.database,
                args.table,
                args.metadata_transport,
                client,
                webform_client,
            ).to_dict()
        
        elif args.command == "plan":
            metadata = _load_metadata(
                args.database,
                args.table,
                args.metadata_transport,
                client,
                webform_client,
            )
            batches = plan_all_values(
                metadata,
                max_cells=args.max_cells or settings.max_cells,
            )
            result = {
                "database": args.database,
                "table": args.table,
                "title": metadata.title,
                "total_cells": metadata.total_cells,
                "max_cells": args.max_cells or settings.max_cells,
                "batch_count": len(batches),
                "batches": [batch.to_dict() for batch in batches],
            }
        elif args.command == "fetch":
            result = _run_fetch(args, settings)
        else:  # pragma: no cover - argparse protects this branch
            raise AssertionError(f"unknown command: {args.command}")
    except (PxWebError, ValueError) as error:
        print(f"error: {error}", file=sys.stderr)
        return 1

    print(json.dumps(result, ensure_ascii=False, indent=2))
    return 0

