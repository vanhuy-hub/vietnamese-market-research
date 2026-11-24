from __future__ import annotations

import hashlib
import json
import os
import re
import unicodedata
from datetime import datetime
from pathlib import Path
from typing import Any


def utc_stamp() -> str:
    return datetime.now().astimezone().strftime("%Y%m%dT%H%M%S%z")

# Chuyển:
# Dân số và lao động
# thành:
# dan-so-va-lao-dong
def slugify(value: str) -> str:
    # Unicode decomposition removes Vietnamese tone marks, but đ/Đ are
    # distinct letters and must be mapped before ASCII encoding.
    value = value.replace("Đ", "D").replace("đ", "d")
    normalized = unicodedata.normalize("NFKD", value)
    ascii_value = normalized.encode("ascii", "ignore").decode("ascii")
    slug = re.sub(r"[^a-zA-Z0-9]+", "-", ascii_value).strip("-").lower()
    return slug or "unnamed"


def canonical_json_bytes(value: Any) -> bytes:
    return json.dumps(
        value,
        ensure_ascii=False,
        sort_keys=True,
        separators=(",", ":"),
    ).encode("utf-8")


def sha256_json(value: Any) -> str:
    return hashlib.sha256(canonical_json_bytes(value)).hexdigest()

#snapshot mỗi lần gọi 
class SnapshotStore:
    def __init__(self, root: Path) -> None:
        self.root = root

    def _atomic_write(self, path: Path, body: bytes) -> Path:
        path.parent.mkdir(parents=True, exist_ok=True)
        temporary = path.with_suffix(path.suffix + ".tmp")
        temporary.write_bytes(body)
        os.replace(temporary, path)
        return path

    def write_json(self, relative_path: Path, value: Any) -> Path:
        body = json.dumps(
            value,
            ensure_ascii=False,
            indent=2,
            sort_keys=True,
        ).encode("utf-8")
        return self._atomic_write(self.root / relative_path, body)

    def write_bytes(self, relative_path: Path, body: bytes) -> Path:
        return self._atomic_write(self.root / relative_path, body)

