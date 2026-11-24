from __future__ import annotations

from collections.abc import Callable
from pathlib import Path
from typing import Any

from craweb.client import PxWebClient
from craweb.storage import SnapshotStore, sha256_json, slugify, utc_stamp


Progress = Callable[[str], None]

#catalog : Database → Table → Metadata
def discover_catalog(
    client: PxWebClient,
    store: SnapshotStore,
    *,
    database_filter: str | None = None,
    with_metadata: bool = False,
    progress: Progress | None = None,
) -> dict[str, Any]:
    emit = progress or (lambda _: None)
    run_stamp = utc_stamp()
    databases = client.list_databases()
    if database_filter:
        databases = [
            item
            for item in databases
            if item.database_id == database_filter or item.text == database_filter
        ]
        if not databases:
            raise ValueError(f"database not found: {database_filter}")

    database_rows = [item.to_dict() for item in databases]
    store.write_json(
        Path("catalog") / run_stamp / "databases.json",
        database_rows,
    )

    table_count = 0
    metadata_count = 0
    errors: list[dict[str, str]] = []

    for database in databases:
        emit(f"database: {database.database_id}")
        try:
            tables = client.list_tables(database.database_id)
        except Exception as error:  # keep catalog discovery resumable
            errors.append(
                {"database": database.database_id, "error": str(error)}
            )
            continue

        table_rows = [item.to_dict() for item in tables]
        table_count += len(tables)
        database_slug = slugify(database.database_id)
        store.write_json(
            Path("catalog") / run_stamp / database_slug / "tables.json",
            table_rows,
        )

        if not with_metadata:
            continue

        for table in tables:
            emit(f"  metadata: {table.table_id}")
            try:
                metadata = client.get_metadata(
                    database.database_id,
                    table.table_id,
                )
                value = metadata.to_dict()
                value["metadata_hash"] = sha256_json(value)
                store.write_json(
                    Path("metadata")
                    / run_stamp
                    / database_slug
                    / f"{slugify(table.table_id)}.json",
                    value,
                )
                metadata_count += 1
            except Exception as error:  # continue other tables and report failure
                errors.append(
                    {
                        "database": database.database_id,
                        "table": table.table_id,
                        "error": str(error),
                    }
                )

    manifest = {
        "run_stamp": run_stamp,
        "database_count": len(databases),
        "table_count": table_count,
        "metadata_count": metadata_count,
        "with_metadata": with_metadata,
        "errors": errors,
    }
    store.write_json(Path("catalog") / run_stamp / "manifest.json", manifest)
    return manifest

