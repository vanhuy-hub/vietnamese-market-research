from __future__ import annotations

import argparse
import json
import sys
from pathlib import Path

from craweb.client import PxWebClient, PxWebError
from craweb.config import Settings
from craweb.discovery import discover_catalog
from craweb.jsonstat_response import normalize_json_stat_response
from craweb.query_planner import QueryBatch, plan_all_values
from craweb.storage import SnapshotStore, sha256_json, slugify, utc_stamp
from craweb.webform_client import PxWebFormClient

#cli tương tác người dùng : 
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

    plan = subparsers.add_parser("plan", help="plan all-value POST batches")
    plan.add_argument("database")
    plan.add_argument("table")
    plan.add_argument("--max-cells", type=int)
    plan.add_argument("--format", default="json-stat2")

    fetch = subparsers.add_parser("fetch", help="fetch every value from a table")
    fetch.add_argument("database")
    fetch.add_argument("table")
    fetch.add_argument("--max-cells", type=int)
    fetch.add_argument("--format", default="json-stat")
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

def _run_fetch(
    args: argparse.Namespace,
    settings: Settings,
) -> dict:
    client = PxWebClient(settings)
    webform_client = PxWebFormClient(settings)
    store = SnapshotStore(settings.raw_dir)

    metadata = client.get_metadata(
        args.database,
        args.table,
    )

    transport = (
        "api-batch"
        if args.transport == "api"
        else args.transport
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

    store.write_json(
        relative_root / "manifest.json",
        manifest,
    )

    return manifest


def main(argv: list[str] | None = None) -> int:
    args = _parser().parse_args(argv)
    settings = Settings.from_env()
    client = PxWebClient(settings)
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

            result = client.get_metadata(args.database, args.table).to_dict()
        
        elif args.command == "plan":
            metadata = client.get_metadata(args.database, args.table)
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

