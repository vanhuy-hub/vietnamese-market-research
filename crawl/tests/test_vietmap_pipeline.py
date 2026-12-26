"""Kiểm thử offline budget và chặn trùng tọa độ của CLI VIETMAP."""
import sys
import json
from tempfile import TemporaryDirectory
import unittest
from pathlib import Path
from unittest.mock import patch
from urllib.error import HTTPError

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "scripts"))
import geocode_danang_enterprises_vietmap as cli


class VietmapPipelineTests(unittest.TestCase):
    def test_default_output_and_cache_are_separate(self):
        self.assertEqual(cli.OUT, cli.ROOT / "backend" / "data" / "danang-enterprises-vietmap-staging")
        self.assertEqual(cli.CACHE, cli.DATA / "danang-enterprises-vietmap-staging" / "cache" / "vietmap-v4.json")
    def test_daily_stats_keep_existing_counts(self):
        day = cli.datetime.now(cli.ICT).date().isoformat()
        cache = {"daily": {day: {"place": 450}}, "last_request_at": 0}
        stats = cli.DailyRequestStats(cache)
        with patch.object(cli, "write_json") as write, patch.object(cli.time, "sleep"):
            stats("place")
            cli.DailyRequestStats(cache)("search")
        self.assertEqual(cache["daily"][day], {"place": 451, "search": 1})
        self.assertEqual(write.call_count, 2)

    def test_run_limit_stops_before_request(self):
        client = cli.VietmapV4Client(api_key="test-key", max_place_requests=0)
        with patch.object(client._opener, "open") as request:
            with self.assertRaises(cli.VietmapStopError) as error:
                client._request("place", {})
            self.assertEqual(error.exception.endpoint, "place")
            self.assertIsNone(error.exception.status)
            request.assert_not_called()

    def test_default_does_not_stop_at_local_request_count(self):
        client = cli.VietmapV4Client(api_key="test-key")
        client._counts["place"] = 900
        with patch.object(client._opener, "open", side_effect=HTTPError(
                "https://example.invalid", 429, "Too Many Requests", {}, None)) as request:
            with self.assertRaises(cli.VietmapStopError) as error:
                client._request("place", {})
            self.assertEqual(error.exception.status, 429)
            self.assertEqual(client.counts["place"], 901)
            request.assert_called_once()
            with self.assertRaises(cli.VietmapStopError):
                client._request("place", {})
            request.assert_called_once()

    def test_resume_valid_temp_checkpoint(self):
        with TemporaryDirectory() as directory:
            path = Path(directory) / "cache.json"
            temp = path.with_name(path.name + ".tmp")
            old = {"version": 1, "search": {"a": {"candidates": []}},
                   "place": {}, "daily": {}, "last_request_at": 10}
            new = {**old, "place": {"ref": {"candidate": None}}, "last_request_at": 11}
            path.write_text(json.dumps(old), encoding="utf-8")
            temp.write_text(json.dumps(new), encoding="utf-8")
            with patch.object(cli, "CACHE", path):
                self.assertEqual(cli.load_cache(), new)
            self.assertEqual(json.loads(path.read_text(encoding="utf-8")), new)
            self.assertFalse(temp.exists())

    def test_resume_rejects_conflicting_checkpoint(self):
        with TemporaryDirectory() as directory:
            path = Path(directory) / "cache.json"
            temp = path.with_name(path.name + ".tmp")
            old = {"version": 1, "search": {"a": {"candidates": []}},
                   "place": {}, "daily": {}, "last_request_at": 10}
            new = {**old, "search": {}, "last_request_at": 11}
            path.write_text(json.dumps(old), encoding="utf-8")
            temp.write_text(json.dumps(new), encoding="utf-8")
            with patch.object(cli, "CACHE", path):
                with self.assertRaises(ValueError):
                    cli.load_cache()
            self.assertTrue(temp.exists())
            self.assertEqual(json.loads(path.read_text(encoding="utf-8")), old)

    def test_pending(self):
        row = {"name": "Alpha", "query": "12 Đường A, Đà Nẵng", "office_address": "12 Đường A"}
        result, done = cli.lookup_row(row, {"search": {}, "place": {}})
        self.assertFalse(done)
        self.assertEqual(result["geocode_status"], "pending")

    def test_collision_distinct_addresses(self):
        def row(n, address):
            return {"source_row": n, "name": f"Company {n}", "tax_code": str(n),
                    "office_address": address, "geocode_status": "needs_review",
                    "suggested_latitude": 16.05, "suggested_longitude": 108.2,
                    "candidates": []}
        rows = [row(2, "12 đường A"), row(3, "14 đường A")]
        report = cli.flag_collisions(rows)
        self.assertEqual(report["conflicting_rows"], [2, 3])
        self.assertTrue(all(r["suggested_latitude"] is None for r in rows))

    def test_same_address_preserved(self):
        rows = [{"source_row": n, "name": f"Company {n}", "tax_code": str(n),
                 "office_address": "12 đường A", "geocode_status": "needs_review",
                 "suggested_latitude": 16.05, "suggested_longitude": 108.2,
                 "candidates": []} for n in (2, 3)]
        report = cli.flag_collisions(rows)
        self.assertFalse(report["conflicting_rows"])
        self.assertTrue(all(r["suggested_latitude"] is not None for r in rows))


if __name__ == "__main__":
    unittest.main()
