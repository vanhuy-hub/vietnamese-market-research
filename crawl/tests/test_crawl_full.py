"""Kiểm thử target-file của full crawler mà không thực hiện HTTP request."""

import json
import tempfile
import unittest
from pathlib import Path

from scripts.crawl_full import load_target_file


class CrawlTargetFileTests(unittest.TestCase):
    def _write(self, directory: str, document: object) -> Path:
        path = Path(directory) / "targets.json"
        path.write_text(
            json.dumps(document, ensure_ascii=False),
            encoding="utf-8",
        )
        return path

    def test_loads_reviewed_targets(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            path = self._write(
                directory,
                {
                    "version": 1,
                    "targets": [
                        {
                            "database": "Thương mại",
                            "table": "V08.02.px",
                            "title": "Doanh thu bán lẻ",
                        }
                    ],
                },
            )

            targets = load_target_file(path)

        self.assertEqual(len(targets), 1)
        self.assertEqual(targets[0].database, "Thương mại")
        self.assertEqual(targets[0].table, "V08.02.px")

    def test_rejects_duplicate_target(self) -> None:
        duplicate = {
            "database": "Thương mại",
            "table": "V08.02.px",
        }
        with tempfile.TemporaryDirectory() as directory:
            path = self._write(
                directory,
                {"version": 1, "targets": [duplicate, duplicate]},
            )

            with self.assertRaisesRegex(ValueError, "target bị lặp"):
                load_target_file(path)

    def test_rejects_empty_target_list(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            path = self._write(
                directory,
                {"version": 1, "targets": []},
            )

            with self.assertRaisesRegex(ValueError, "danh sách không rỗng"):
                load_target_file(path)

    def test_loads_fixed_reference_period(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            path = self._write(
                directory,
                {
                    "version": 1,
                    "targets": [
                        {
                            "database": "Đầu tư và xây dựng",
                            "table": "V04.14.px",
                            "title": "FDI đến 31/12/2024",
                            "reference_period": {
                                "mode": "fixed",
                                "year": 2024,
                                "kind": "stock_as_of",
                                "label": "31/12/2024",
                            },
                        }
                    ],
                },
            )

            targets = load_target_file(path)

        self.assertEqual(targets[0].reference_period["year"], 2024)


if __name__ == "__main__":
    unittest.main()
