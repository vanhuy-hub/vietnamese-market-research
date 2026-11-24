from __future__ import annotations

import math
from dataclasses import dataclass
from typing import Any

from craweb.models import PxTableMetadata

#Chia batch , do api chọn demension gửi lên server dạng post 
#PGWeb giới hạn số ô tối đa cho 1 query => chia nhiều batch khi số ô >= max_cell (50000)
#Khi lỗi thì retry cũng nhẹ hơn , chỉ retry batch lỗi  
@dataclass(frozen=True)
class QueryBatch:
    index: int
    selections: dict[str, tuple[str, ...]]
    cell_count: int


    """     payload() chuyển batch thành request chuẩn PXWeb:
    # {
    #   "query": [
    #     {
    #       "code": "Địa phương",
    #       "selection": {
    #         "filter": "item",
    #         "values": ["0", "1"]
    #       }
    #     }
    #   ],
    #   "response": {
    #     "format": "json-stat2"
    #   }
    # }
     Thứ tự dimension được giữ nguyên theo metadata."""
    def payload(self, response_format: str = "json-stat2") -> dict[str, Any]:
        return {
            "query": [
                {
                    "code": code,
                    "selection": {
                        "filter": "item",
                        "values": list(values),
                    },
                }
                for code, values in self.selections.items()
            ],
            "response": {"format": response_format},
        }

    def to_dict(self) -> dict[str, Any]:
        return {
            "index": self.index,
            "cell_count": self.cell_count,
            "selections": {
                code: list(values) for code, values in self.selections.items()
            },
        }

#Tính số ô 
# Ví dụ:
# 70 × 15 × 3 = 3.150
def count_cells(selections: dict[str, tuple[str, ...]]) -> int:
    if not selections:
        return 0
    return math.prod(len(values) for values in selections.values())

#Logic chia batch 
#Bắt đầu toàn bộ values => tính số ô :cells = count_cells(selection)
#Nếu cel <= max_cell => giữ batch và gọi query 
#Elsse => chia dimension thành 2 nửa 
def plan_all_values(
    metadata: PxTableMetadata,
    max_cells: int = 50_000,
) -> list[QueryBatch]:
    if max_cells < 1:
        raise ValueError("max_cells must be positive")
    if not metadata.dimensions:
        return []

    initial = {
        dimension.code: dimension.values for dimension in metadata.dimensions
    }
    if any(not values for values in initial.values()):
        raise ValueError("all dimensions must contain at least one value")

    queue = [initial]
    completed: list[dict[str, tuple[str, ...]]] = []

    while queue:
        selection = queue.pop(0)
        cells = count_cells(selection)
        if cells <= max_cells:
            completed.append(selection)
            continue

        candidates = [
            (len(values), code)
            for code, values in selection.items()
            if len(values) > 1
        ]
        if not candidates:
            raise ValueError(
                f"cannot split a {cells}-cell query below max_cells={max_cells}"
            )

        _, split_code = max(candidates)
        values = selection[split_code]
        midpoint = len(values) // 2
        left = dict(selection)
        right = dict(selection)
        left[split_code] = values[:midpoint]
        right[split_code] = values[midpoint:]
        queue.extend((left, right))

    return [
        QueryBatch(
            index=index,
            selections=selection,
            cell_count=count_cells(selection),
        )
        for index, selection in enumerate(completed, start=1)
    ]

