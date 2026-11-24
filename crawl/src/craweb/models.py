#Mô hình dữ liệu PXWeb 

from __future__ import annotations

from dataclasses import asdict, dataclass, field
from typing import Any

#Đại diện cho 1 db 
#   [{
#         "dbid": "Công nghiệp",
#         "text": "Công nghiệp"
#     },... ]
@dataclass(frozen=True)
class PxDatabase:
    database_id: str
    text: str

    @classmethod
    def from_api(cls, value: dict[str, Any]) -> "PxDatabase":
        return cls(
            database_id=str(value["dbid"]),
            text=str(value.get("text") or value["dbid"]),
        )

    def to_dict(self) -> dict[str, Any]:
        return asdict(self)


# Đại diện cho dữ liệu bảng api trả về:
# [
#     {
#         "id": "V02.01.px",
#         "type": "t",
#         "text": "Diện tích, dân số và mật độ dân số phân theo địa phương",
#         "updated": "2026-08-20T01:32:04"
#     },
#     {
#         "id": "V02.02.px",
#         "type": "t",
#         "text": "Dân số trung bình phân theo giới tính và thành thị, nông thôn",
#         "updated": "2026-08-20T01:32:04"
#     },]
@dataclass(frozen=True)
class PxTable:
    table_id: str
    text: str
    table_type: str = "t"
    updated: str | None = None

    @classmethod
    def from_api(cls, value: dict[str, Any]) -> "PxTable":
        updated = value.get("updated")
        return cls(
            table_id=str(value["id"]),
            text=str(value.get("text") or value["id"]),
            table_type=str(value.get("type") or "t"),
            updated=None if updated is None else str(updated),
        )

    def to_dict(self) -> dict[str, Any]:
        return asdict(self)

#Đại diện cho 1 chiều của bảng 
# PxDimension(
#     code="Năm",
#     text="Năm",
#     values=("0", "1"),
#     value_texts=("2024", "2025"),
#     is_time=True
# )
@dataclass(frozen=True)
class PxDimension:
    code: str
    text: str
    values: tuple[str, ...]
    value_texts: tuple[str, ...]
    is_time: bool = False
    elimination: bool = False

    @classmethod
    def from_api(cls, value: dict[str, Any]) -> "PxDimension":
        codes = tuple(str(item) for item in value.get("values", []))
        labels = tuple(str(item) for item in value.get("valueTexts", []))
        #Nếu api trả số lượng label ko khớp code => dùng code làm fallback 
        if len(labels) != len(codes):
            labels = codes
        return cls(
            code=str(value["code"]),
            text=str(value.get("text") or value["code"]),
            values=codes,
            value_texts=labels,
            is_time=bool(value.get("time", False)),
            elimination=bool(value.get("elimination", False)),
        )

    def to_dict(self) -> dict[str, Any]:
        result = asdict(self)
        result["value_count"] = len(self.values)
        return result


#Đại diện metadata hoàn chỉnh của một bảng:
@dataclass(frozen=True)
class PxTableMetadata:
    database_id: str
    table_id: str
    title: str
    dimensions: tuple[PxDimension, ...]
    raw_notes: tuple[str, ...] = field(default_factory=tuple)

    @classmethod
    def from_api(
        cls,
        database_id: str,
        table_id: str,
        value: dict[str, Any],
    ) -> "PxTableMetadata":
        notes = value.get("note") or value.get("notes") or []
        if isinstance(notes, str):
            notes = [notes]
        return cls(
            database_id=database_id,
            table_id=table_id,
            title=str(value.get("title") or table_id),
            dimensions=tuple(
                PxDimension.from_api(item)
                for item in value.get("variables", [])
            ),
            raw_notes=tuple(str(item) for item in notes),
        )

    #Tính số ô dựa vào * số lượng giá trị trong các demension 
    #70 địa phương × 15 năm × 3 chỉ tiêu = 3.150 ô
    #Mục đích : do api chọn phải gửi post + payload field chọn 
    @property
    def total_cells(self) -> int:
        total = 1
        for dimension in self.dimensions:
            total *= len(dimension.values)
        return total if self.dimensions else 0

    def to_dict(self) -> dict[str, Any]:
        return {
            "database_id": self.database_id,
            "table_id": self.table_id,
            "title": self.title,
            "dimensions": [item.to_dict() for item in self.dimensions],
            "raw_notes": list(self.raw_notes),
            "total_cells": self.total_cells,
        }

