"""Unit tests for address normalization and candidate validation (no HTTP)."""
import importlib.util
import unittest
from unittest.mock import patch
from pathlib import Path

SPEC = importlib.util.spec_from_file_location(
    "geocode_danang_enterprises",
    Path(__file__).resolve().parents[1] / "scripts" / "geocode_danang_enterprises.py",
)
module = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(module)


class GeocodingTests(unittest.TestCase):
    def test_default_output_and_cache_are_separate(self):
        self.assertEqual(module.DEFAULT_OUT, module.BACKEND_DATA / "danang-enterprises-nominatim-staging")
        self.assertEqual(module.CACHE_DIR, module.DATA / "danang-enterprises-staging" / "cache")
    def test_atomic_replace_retries_permission_error(self):
        temp = Path("cache.json.tmp")
        path = Path("cache.json")
        with patch.object(type(temp), "replace", side_effect=[PermissionError(), PermissionError(), None]) as commit, patch.object(module.time, "sleep") as sleep:
            module.replace_json_file(temp, path)
        self.assertEqual(commit.call_count, 3)
        self.assertEqual([call.args[0] for call in sleep.call_args_list], [0.25, 0.5])

    def test_atomic_replace_permanently_locked(self):
        temp = Path("cache.json.tmp")
        with patch.object(type(temp), "replace", side_effect=PermissionError()) as commit, patch.object(module.time, "sleep"):
            with self.assertRaises(PermissionError):
                module.replace_json_file(temp, Path("cache.json"))
        self.assertEqual(commit.call_count, 7)

    def test_address(self):
        address = module.normalize_address("Lo D3, KCN Hoa Khanh, Q. Lien Chieu")
        self.assertIn("da nang", module.folded(address))
        self.assertIn("khu cong nghiep", module.folded(address))

    def test_empty(self):
        self.assertEqual(module.normalize_address(None), "")
        self.assertEqual(module.normalize_address("-"), "")
        self.assertEqual(module.candidates_from_response([]), [])

    def test_candidate(self):
        result = module.candidates_from_response([
            {"lat": "16.0", "lon": "108.0", "display_name": "sample"}
        ])
        self.assertEqual(result[0]["longitude"], 108.0)
        self.assertEqual(result[0]["latitude"], 16.0)

    def test_bad_coordinate_or_response(self):
        for payload in [{"error": "test"}, [{"lat": "nan", "lon": "108"}],
                        [{"lat": "91", "lon": "108"}]]:
            with self.assertRaises(ValueError):
                module.candidates_from_response(payload)

    def test_retry_after(self):
        self.assertEqual(module.retry_after_seconds("120"), 120)



    def test_query_plan_industrial(self):
        row = {"name": "Cong ty ABC", "query": module.normalize_address(
            "Lô D3, đường số 4, KCN Hòa Khánh, P. Hòa Khánh Bắc, Q. Liên Chiểu, TP. Đà Nẵng")}
        parts = module.split_address(row["query"])
        self.assertEqual(parts["lot"], "Lô D3")
        self.assertEqual(parts["street"], "đường số 4")
        self.assertEqual(parts["industrial_park"], "Khu công nghiệp Hòa Khánh")
        plan = module.query_plan(row)
        self.assertEqual([s["stage"] for s in plan],
                         ["company_address", "full_address", "street", "industrial_park"])
        self.assertNotIn("Lô D3", plan[2]["query"])
        self.assertNotIn("đường số 4", plan[3]["query"])

    def test_cached_full_address_and_road(self):
        row = {"name": "Cong ty ABC", "query": module.normalize_address(
            "Lô D3, đường số 4, KCN Hòa Khánh, Đà Nẵng")}
        plan = module.query_plan(row)
        road = {"latitude": 16.1, "longitude": 108.1, "category": "highway",
                "type": "unclassified", "address": {"road": "Đường số 4"},
                "matched_address": "Đường số 4, Khu công nghiệp Hòa Khánh, Đà Nẵng, Việt Nam"}
        cache = {"entries": {
            plan[1]["key"]: {"candidates": [road], "fetched_at": "2026-12-20T00:00:00Z"}
        }}
        result, next_step = module.evaluate(row, cache)
        self.assertEqual(next_step["stage"], "company_address")
        self.assertIsNone(result["latitude"])
        self.assertEqual(result["suggested_latitude"], 16.1)
        self.assertEqual(result["location_accuracy"], "street_approximate")
        cache["entries"][plan[0]["key"]] = {"candidates": [], "fetched_at": "2026-12-20T00:00:01Z"}
        result, next_step = module.evaluate(row, cache)
        self.assertIsNone(next_step)
        self.assertTrue(result["search_complete"])
        wrong = {**road, "matched_address": "Đường số 4, Khu công nghiệp Hòa Khánh mở rộng, Đà Nẵng"}
        self.assertEqual(module.candidate_precision(row, wrong)[0], 0)

    def test_house_match_not_verified(self):
        row = {"name": "Cong ty ABC", "query": module.normalize_address(
            "43 Thành Thái, Cẩm Lệ, Đà Nẵng")}
        candidate = {"latitude": 16.1, "longitude": 108.1, "category": "building",
                     "type": "yes", "address": {"house_number": "43", "road": "Thành Thái"},
                     "matched_address": "43, Thành Thái, Cẩm Lệ, Đà Nẵng"}
        cache = {"entries": {row["query"].casefold(): {
            "candidates": [candidate], "fetched_at": "2026-12-20T00:00:00Z"}}}
        result, next_step = module.evaluate(row, cache)
        self.assertIsNone(next_step)
        self.assertEqual(result["precision_class"], "potential_exact")
        self.assertEqual(result["location_accuracy"], "address_match_candidate")
        self.assertIsNone(result["latitude"])

    def test_failed_query_moves_to_fallback(self):
        row = {"name": "Cong ty ABC", "query": module.normalize_address(
            "Lô D3, đường số 4, KCN Hòa Khánh, Đà Nẵng")}
        plan = module.query_plan(row)
        cache = {"entries": {s["key"]: {"candidates": [], "fetched_at": "2026-12-20T00:00:00Z"}
                             for s in plan[:2]}}
        _, next_step = module.evaluate(row, cache)
        self.assertEqual(next_step["stage"], "street")
        cache["entries"][plan[2]["key"]] = {"candidates": [], "fetched_at": "2026-12-20T00:00:00Z"}
        _, next_step = module.evaluate(row, cache)
        self.assertEqual(next_step["stage"], "industrial_park")


if __name__ == "__main__":
    unittest.main()
