import unittest

from craweb.models import PxTableMetadata


class MetadataTests(unittest.TestCase):
    def test_parses_dimensions_and_counts_cells(self) -> None:
        metadata = PxTableMetadata.from_api(
            "Dân số và lao động",
            "V02.01.px",
            {
                "title": "Dân số theo địa phương",
                "variables": [
                    {
                        "code": "Địa phương",
                        "text": "Địa phương",
                        "values": ["0", "1", "2"],
                        "valueTexts": ["Cả nước", "Hà Nội", "Đà Nẵng"],
                    },
                    {
                        "code": "Năm",
                        "text": "Năm",
                        "values": ["0", "1"],
                        "valueTexts": ["2024", "2025"],
                        "time": True,
                    },
                ],
            },
        )

        self.assertEqual(metadata.title, "Dân số theo địa phương")
        self.assertEqual(metadata.total_cells, 6)
        self.assertTrue(metadata.dimensions[1].is_time)

    def test_falls_back_to_codes_when_labels_do_not_match(self) -> None:
        metadata = PxTableMetadata.from_api(
            "db",
            "table",
            {
                "variables": [
                    {
                        "code": "x",
                        "values": ["a", "b"],
                        "valueTexts": ["only-one-label"],
                    }
                ]
            },
        )
        self.assertEqual(metadata.dimensions[0].value_texts, ("a", "b"))


if __name__ == "__main__":
    unittest.main()

