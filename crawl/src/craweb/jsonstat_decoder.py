from __future__ import annotations

import csv
import json
import math
from collections.abc import Iterator, Mapping, Sequence
from dataclasses import dataclass
from pathlib import Path
from typing import Any


class JsonStatDecodeError(ValueError):
    """Raised when a JSON-stat document is inconsistent or unsupported."""


@dataclass(frozen=True)
class Category:
    code: str
    label: str


@dataclass(frozen=True)
class Dimension:
    dimension_id: str
    label: str
    categories: tuple[Category, ...]


@dataclass(frozen=True)
class DatasetSchema:
    dimensions: tuple[Dimension, ...]
    sizes: tuple[int, ...]

    @property
    def total_cells(self) -> int:
        return math.prod(self.sizes)


def load_json_stat(path: str | Path) -> dict[str, Any]:
    """Load a JSON-stat export, tolerating the trailing NUL used by NSO."""
    body = Path(path).read_bytes().rstrip(b"\x00")
    try:
        document = json.loads(body.decode("utf-8-sig"))
    except (UnicodeDecodeError, json.JSONDecodeError) as error:
        raise JsonStatDecodeError(f"invalid JSON-stat file: {error}") from error
    if not isinstance(document, dict):
        raise JsonStatDecodeError("JSON-stat root must be an object")
    return document


def _dataset(document: Mapping[str, Any]) -> Mapping[str, Any]:
    # NSO exports JSON-stat 1.x as {"dataset": {...}} while JSON-stat2 puts
    # the dataset object at the root. Supporting both keeps the decoder reusable.
    value = document.get("dataset", document)
    if not isinstance(value, Mapping):
        raise JsonStatDecodeError("JSON-stat dataset must be an object")
    return value


def _ids_and_sizes(
    dataset: Mapping[str, Any], dimension: Mapping[str, Any]
) -> tuple[tuple[str, ...], tuple[int, ...]]:
    raw_ids = dataset.get("id", dimension.get("id"))
    raw_sizes = dataset.get("size", dimension.get("size"))
    if not isinstance(raw_ids, Sequence) or isinstance(raw_ids, (str, bytes)):
        raise JsonStatDecodeError("dataset dimension ids are missing")
    if not isinstance(raw_sizes, Sequence) or isinstance(raw_sizes, (str, bytes)):
        raise JsonStatDecodeError("dataset dimension sizes are missing")

    ids = tuple(str(item) for item in raw_ids)
    try:
        sizes = tuple(int(item) for item in raw_sizes)
    except (TypeError, ValueError) as error:
        raise JsonStatDecodeError("dimension sizes must be integers") from error
    if len(ids) != len(sizes):
        raise JsonStatDecodeError("dimension id and size counts differ")
    if not ids or any(size < 1 for size in sizes):
        raise JsonStatDecodeError("all dimensions must have a positive size")
    return ids, sizes


def _ordered_category_codes(category: Mapping[str, Any], size: int) -> tuple[str, ...]:
    index = category.get("index")
    if isinstance(index, Mapping):
        ordered: list[str | None] = [None] * size
        for raw_code, raw_position in index.items():
            try:
                position = int(raw_position)
            except (TypeError, ValueError) as error:
                raise JsonStatDecodeError("category position must be an integer") from error
            if position < 0 or position >= size:
                raise JsonStatDecodeError(
                    f"category position {position} is outside dimension size {size}"
                )
            if ordered[position] is not None:
                raise JsonStatDecodeError(f"duplicate category position {position}")
            ordered[position] = str(raw_code)
        if any(code is None for code in ordered):
            raise JsonStatDecodeError("category index does not fill the dimension")
        return tuple(code for code in ordered if code is not None)

    if isinstance(index, Sequence) and not isinstance(index, (str, bytes)):
        codes = tuple(str(code) for code in index)
        if len(codes) != size:
            raise JsonStatDecodeError("category index size does not match dimension")
        return codes

    labels = category.get("label")
    if isinstance(labels, Mapping) and len(labels) == size:
        return tuple(str(code) for code in labels)
    raise JsonStatDecodeError("category index is missing")


def parse_schema(document: Mapping[str, Any]) -> DatasetSchema:
    dataset = _dataset(document)
    raw_dimension = dataset.get("dimension")
    if not isinstance(raw_dimension, Mapping):
        raise JsonStatDecodeError("dataset.dimension is missing")
    ids, sizes = _ids_and_sizes(dataset, raw_dimension)

    dimensions: list[Dimension] = []
    for dimension_id, size in zip(ids, sizes):
        raw_item = raw_dimension.get(dimension_id)
        if not isinstance(raw_item, Mapping):
            raise JsonStatDecodeError(f"dimension {dimension_id!r} is missing")
        category = raw_item.get("category")
        if not isinstance(category, Mapping):
            raise JsonStatDecodeError(
                f"dimension {dimension_id!r} has no category metadata"
            )
        codes = _ordered_category_codes(category, size)
        raw_labels = category.get("label", {})
        labels = (
            {str(code): str(label) for code, label in raw_labels.items()}
            if isinstance(raw_labels, Mapping)
            else {}
        )
        dimensions.append(
            Dimension(
                dimension_id=dimension_id,
                label=str(raw_item.get("label") or dimension_id),
                categories=tuple(
                    Category(code=code, label=labels.get(code, code))
                    for code in codes
                ),
            )
        )
    return DatasetSchema(tuple(dimensions), sizes)


def _cell(container: Any, index: int, total_cells: int, field: str) -> Any:
    if container is None:
        return None
    if isinstance(container, Mapping):
        return container.get(str(index), container.get(index))
    if isinstance(container, Sequence) and not isinstance(container, (str, bytes)):
        if len(container) != total_cells:
            raise JsonStatDecodeError(
                f"dataset.{field} length {len(container)} != {total_cells}"
            )
        return container[index]
    raise JsonStatDecodeError(f"dataset.{field} must be an array or sparse object")


def _coordinates(linear_index: int, sizes: tuple[int, ...]) -> tuple[int, ...]:
    # JSON-stat uses row-major order: the last dimension changes fastest.
    result: list[int] = []
    remainder = linear_index
    for position, size in enumerate(sizes):
        stride = math.prod(sizes[position + 1 :])
        coordinate = remainder // stride if stride else 0
        result.append(coordinate % size)
        remainder %= stride if stride else 1
    return tuple(result)


def iter_observations(
    document: Mapping[str, Any], *, include_nulls: bool = True
) -> Iterator[dict[str, Any]]:
    """Yield structured observations without loading a second full row list."""
    dataset = _dataset(document)
    schema = parse_schema(document)
    values = dataset.get("value")
    statuses = dataset.get("status")
    if values is None:
        raise JsonStatDecodeError("dataset.value is missing")

    for linear_index in range(schema.total_cells):
        value = _cell(values, linear_index, schema.total_cells, "value")
        if value is None and not include_nulls:
            continue
        coordinates = _coordinates(linear_index, schema.sizes)
        dimensions: dict[str, dict[str, str]] = {}
        for dimension, coordinate in zip(schema.dimensions, coordinates):
            category = dimension.categories[coordinate]
            dimensions[dimension.dimension_id] = {
                "code": category.code,
                "label": category.label,
            }
        observation: dict[str, Any] = {
            "index": linear_index,
            "dimensions": dimensions,
            "value": value,
        }
        if statuses is not None:
            observation["status"] = _cell(
                statuses, linear_index, schema.total_cells, "status"
            )
        yield observation


def iter_flat_rows(
    document: Mapping[str, Any],
    *,
    include_nulls: bool = True,
    include_codes: bool = True,
    include_index: bool = False,
) -> Iterator[dict[str, Any]]:
    """Yield database/CSV-friendly rows with one column per dimension."""
    for observation in iter_observations(document, include_nulls=include_nulls):
        row: dict[str, Any] = {}
        if include_index:
            row["__index"] = observation["index"]
        for dimension_id, category in observation["dimensions"].items():
            if include_codes:
                row[f"{dimension_id}__code"] = category["code"]
            row[dimension_id] = category["label"]
        row["value"] = observation["value"]
        if "status" in observation:
            row["status"] = observation["status"]
        yield row


def decode_file(
    path: str | Path,
    *,
    include_nulls: bool = True,
    include_codes: bool = True,
) -> Iterator[dict[str, Any]]:
    document = load_json_stat(path)
    yield from iter_flat_rows(
        document,
        include_nulls=include_nulls,
        include_codes=include_codes,
    )


def write_csv(
    input_path: str | Path,
    output_path: str | Path,
    *,
    include_nulls: bool = True,
    include_codes: bool = True,
) -> int:
    rows = decode_file(
        input_path,
        include_nulls=include_nulls,
        include_codes=include_codes,
    )
    try:
        first = next(rows)
    except StopIteration:
        raise JsonStatDecodeError("JSON-stat dataset has no observations") from None

    count = 0
    output = Path(output_path)
    output.parent.mkdir(parents=True, exist_ok=True)
    with output.open("w", encoding="utf-8-sig", newline="") as handle:
        writer = csv.DictWriter(handle, fieldnames=list(first))
        writer.writeheader()
        writer.writerow(first)
        count = 1
        for row in rows:
            writer.writerow(row)
            count += 1
    return count

