"""Tests for loading crawl/.env without exposing secret values."""

from __future__ import annotations

import os
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

from craweb.env import load_env_file


class EnvLoaderTests(unittest.TestCase):
    def test_loads_bom_quotes_and_comments(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / ".env"
            path.write_text(
                "\ufeffDATABASE_URL=postgres://db/example\n"
                'DOUBLE_QUOTED="hello world"\n'
                "SINGLE_QUOTED='xin chào'\n"
                "WITH_COMMENT=value # ignored\n",
                encoding="utf-8",
            )
            with patch.dict(os.environ, {}, clear=True):
                loaded = load_env_file(path)
                self.assertEqual(loaded, 4)
                self.assertEqual(
                    os.environ["DATABASE_URL"],
                    "postgres://db/example",
                )
                self.assertEqual(os.environ["DOUBLE_QUOTED"], "hello world")
                self.assertEqual(os.environ["SINGLE_QUOTED"], "xin chào")
                self.assertEqual(os.environ["WITH_COMMENT"], "value")

    def test_existing_process_value_has_priority(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / ".env"
            path.write_text("DATABASE_URL=from-file\n", encoding="utf-8")
            with patch.dict(
                os.environ,
                {"DATABASE_URL": "from-terminal"},
                clear=True,
            ):
                loaded = load_env_file(path)
                self.assertEqual(loaded, 0)
                self.assertEqual(os.environ["DATABASE_URL"], "from-terminal")


if __name__ == "__main__":
    unittest.main()
