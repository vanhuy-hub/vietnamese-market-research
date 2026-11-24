import tempfile
import unittest
from pathlib import Path

from craweb.jsonstat_decoder import (
    JsonStatDecodeError,
    iter_flat_rows,
    iter_observations,
    parse_schema,
    write_csv,
)


DOCUMENT = {
    "dataset": {
        "dimension": {
            "geo": {
                "label": "Geography",
                "category": {
                    "index": {"VN": 0, "HN": 1},
                    "label": {"VN": "Việt Nam", "HN": "Hà Nội"},
                },
            },
            "year": {
                "label": "Year",
                "category": {
                    "index": {"2024": 0, "2025": 1},
                    "label": {"2024": "2024", "2025": "2025"},
                },
            },
            "id": ["geo", "year"],
            "size": [2, 2],
            "role": {"time": ["year"]},
        },
        "value": [100, 110, 10, None],
        "status": [None, "p", None, "m"],
    }
}


class JsonStatDecoderTests(unittest.TestCase):
    def test_parses_nso_json_stat_1_schema(self) -> None:
        schema = parse_schema(DOCUMENT)
        self.assertEqual(schema.sizes, (2, 2))
        self.assertEqual(schema.total_cells, 4)
        self.assertEqual(schema.dimensions[0].categories[1].label, "Hà Nội")

    def test_last_dimension_changes_fastest(self) -> None:
        observations = list(iter_observations(DOCUMENT))
        self.assertEqual(observations[0]["dimensions"]["geo"]["code"], "VN")
        self.assertEqual(observations[0]["dimensions"]["year"]["code"], "2024")
        self.assertEqual(observations[1]["dimensions"]["geo"]["code"], "VN")
        self.assertEqual(observations[1]["dimensions"]["year"]["code"], "2025")
        self.assertEqual(observations[2]["dimensions"]["geo"]["code"], "HN")
        self.assertEqual(observations[2]["value"], 10)

    def test_flattens_and_can_drop_null_values(self) -> None:
        rows = list(iter_flat_rows(DOCUMENT, include_nulls=False))
        self.assertEqual(len(rows), 3)
        self.assertEqual(
            rows[0],
            {
                "geo__code": "VN",
                "geo": "Việt Nam",
                "year__code": "2024",
                "year": "2024",
                "value": 100,
                "status": None,
            },
        )

    def test_rejects_wrong_dense_value_length(self) -> None:
        broken = {"dataset": {**DOCUMENT["dataset"], "value": [1]}}
        with self.assertRaises(JsonStatDecodeError):
            list(iter_observations(broken))

    def test_writes_utf8_csv(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            source = Path(directory) / "input.json"
            target = Path(directory) / "output.csv"
            import json

            source.write_text(json.dumps(DOCUMENT, ensure_ascii=False), encoding="utf-8")
            count = write_csv(source, target)
            self.assertEqual(count, 4)
            self.assertIn("Hà Nội", target.read_text(encoding="utf-8-sig"))


if __name__ == "__main__":
    unittest.main()

