"""Kiểm tra module xếp hạng ứng viên VIETMAP (không gọi HTTP)."""
import importlib.util
import unittest
from pathlib import Path

SPEC = importlib.util.spec_from_file_location(
    "vietmap_match",
    Path(__file__).resolve().parents[1] / "scripts" / "vietmap_match.py",
)
module = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(module)


class VietmapMatchTests(unittest.TestCase):
    def setUp(self):
        self.row = {
            "name": "Công ty TNHH Hoa Mai",
            "query": "12/3 Ông Ích Đường, Phường Cẩm Lệ, Đà Nẵng, Việt Nam",
        }
        self.item = {
            "name": "Công ty TNHH Hoa Mai",
            "address": "12/3 Ông Ích Đường, Cẩm Lệ, Đà Nẵng",
            "lat": 16.01,
            "lon": 108.18,
            "refid": "sample",
            "raw_data": {"hs_num": "12/3", "street": "Ông Ích Đường",
                         "city": "Đà Nẵng", "ward": "Cẩm Lệ"},
        }

    def test_specific_company_address(self):
        result = module.evaluate(self.row, [self.item])
        self.assertEqual(result["geocode_status"], "needs_review")
        self.assertIsNone(result["latitude"])
        self.assertEqual(result["suggested_latitude"], 16.01)
        self.assertEqual(result["location_accuracy"], "company_match_candidate")

    def test_different_number_not_equivalent(self):
        different = {**self.item, "raw_data": {**self.item["raw_data"], "hs_num": "123"}}
        result = module.evaluate(self.row, [different])
        self.assertIsNone(result["suggested_latitude"])
        self.assertEqual(result["candidates"][0]["match_reason"],
                         "house_number_mismatch_or_missing")

    def test_road_centroid(self):
        road = {**self.item, "name": "Ông Ích Đường", "category": "highway"}
        result = module.evaluate(self.row, [road])
        self.assertEqual(result["candidates"][0]["precision_rank"], 0)
        self.assertIsNone(result["suggested_latitude"])

    def test_parcel_with_lot_and_park(self):
        row = {"name": "Công ty A", "query": "Lô D3, đường số 4, KCN Hòa Khánh, Đà Nẵng"}
        actual = {
            "name": "Công ty A", "address": "Lô D3, đường số 4, Khu công nghiệp Hòa Khánh, Đà Nẵng",
            "lat": 16.07, "lon": 108.13,
        }
        result = module.evaluate(row, [actual])
        self.assertEqual(result["candidates"][0]["precision_rank"], 3)
        self.assertIsNotNone(result["suggested_latitude"])
        centroid = {**actual, "name": "Khu công nghiệp Hòa Khánh", "category": "industrial park"}
        result = module.evaluate(row, [centroid])
        self.assertEqual(result["candidates"][0]["precision_rank"], 0)
        self.assertIsNone(result["suggested_latitude"])

    def test_multiple_exact_candidates(self):
        other = {**self.item, "lat": 16.02}
        result = module.evaluate(self.row, [self.item, other])
        self.assertEqual(result["geocode_status"], "needs_review")
        self.assertIsNone(result["suggested_latitude"])

    def test_invalid_coordinate_empty_and_missing_address(self):
        self.assertIsNone(module.evaluate(self.row, [{**self.item, "lat": "nan"}])["suggested_latitude"])
        self.assertEqual(module.evaluate(self.row, [])["geocode_status"], "not_found")
        self.assertEqual(module.evaluate({}, [])["geocode_status"], "missing_address")

    def test_ward_mismatch(self):
        other = {**self.item, "raw_data": {**self.item["raw_data"], "ward": "Hải Châu"}}
        self.assertIsNone(module.evaluate(self.row, [other])["suggested_latitude"])


if __name__ == "__main__":
    unittest.main()
