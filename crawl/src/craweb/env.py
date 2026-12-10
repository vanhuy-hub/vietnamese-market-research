"""Load the crawl project's .env file without an external dependency."""

from __future__ import annotations

import json
import os
import re
from pathlib import Path


ENV_NAME_PATTERN = re.compile(r"^[A-Za-z_][A-Za-z0-9_]*$")


def load_env_file(path: Path, *, override: bool = False) -> int:
    """Load KEY=VALUE lines; existing process variables win by default."""

    if not path.is_file():
        return 0

    loaded = 0
    for line_number, raw_line in enumerate(
        path.read_text(encoding="utf-8-sig").splitlines(),
        start=1,
    ):
        line = raw_line.strip()
        if not line or line.startswith("#"):
            continue
        if line.startswith("export "):
            line = line[7:].lstrip()
        if "=" not in line:
            raise ValueError(f"{path}:{line_number}: expected KEY=VALUE")

        name, raw_value = line.split("=", 1)
        name = name.strip()
        if not ENV_NAME_PATTERN.fullmatch(name):
            raise ValueError(
                f"{path}:{line_number}: invalid environment variable name"
            )

        value = _parse_env_value(raw_value.strip(), path, line_number)
        if override or name not in os.environ:
            os.environ[name] = value
            loaded += 1
    return loaded


def load_project_env(*, override: bool = False) -> int:
    """Load ``crawl/.env`` regardless of the caller's working directory."""

    project_root = Path(__file__).resolve().parents[2]
    return load_env_file(project_root / ".env", override=override)


def _parse_env_value(value: str, path: Path, line_number: int) -> str:
    if not value:
        return ""
    if value.startswith('"'):
        try:
            decoded = json.loads(value)
        except json.JSONDecodeError as exc:
            raise ValueError(
                f"{path}:{line_number}: invalid double-quoted value"
            ) from exc
        if not isinstance(decoded, str):
            raise ValueError(f"{path}:{line_number}: value must be text")
        return decoded
    if value.startswith("'"):
        if len(value) < 2 or not value.endswith("'"):
            raise ValueError(f"{path}:{line_number}: unterminated quoted value")
        return value[1:-1]

    # Inline comments are recognized only after whitespace so URL fragments
    # and credentials containing '#' are not silently truncated.
    return re.split(r"\s+#", value, maxsplit=1)[0].rstrip()
