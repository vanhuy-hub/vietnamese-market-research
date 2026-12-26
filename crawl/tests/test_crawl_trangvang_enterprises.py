"""Kiểm thử parser Trang Vàng bằng HTML giả lập, không gọi mạng."""
import importlib.util
from pathlib import Path
import unittest

SPEC = importlib.util.spec_from_file_location(
    "trangvang", Path(__file__).resolve().parents[1] / "scripts" / "crawl_trangvang_enterprises.py")
tv = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(tv)


class TestTrangVang(unittest.TestCase):
    def test_parse_and_merge(self):
        url = tv.search_url("danang", "may mặc", 1)
        html = f"""<main><p>(2 kết quả được tìm thấy)</p>
        <article><h2><a href="/listings/123/abc.html">Công ty A</a></h2>
        <p>NGÀNH: <a>May mặc</a></p><p>1 Đường A, Đà Nẵng, Việt Nam</p></article>
        <article><h2><a href="/listings/456/xyz.html">Công ty B</a></h2>
        <p>NGÀNH: Dệt</p><p>2 Đường B, Quảng Nam, Việt Nam</p></article>
        <a href="{tv.search_url('danang', 'may mặc', 2)}">2</a></main>"""
        page = tv.parse_page(html.encode(), url, "danang", "may mặc")
        self.assertEqual(len(page["rows"]), 2)
        self.assertEqual(page["rows"][0]["industry_description"], "May mặc")
        self.assertEqual(page["rows"][0]["office_address"], "1 Đường A, Đà Nẵng, Việt Nam")
        self.assertTrue(page["next_url"].endswith("page=2"))
        rows, issues = tv.merge_pages([page, page])
        self.assertEqual(len(rows), 2)
        self.assertEqual(rows[0]["source_row"], 2)
        self.assertEqual(issues, [])

    def test_missing_and_block(self):
        with self.assertRaises(ValueError):
            tv.parse_page(b"<html>Forbidden</html>", tv.search_url("danang", "may mặc", 1), "danang", "may mặc")

    def test_zero_results(self):
        result = tv.parse_page("<p>(0 kết quả được tìm thấy)</p>".encode(),
                               tv.search_url("danang", "may mặc", 1), "danang", "may mặc")
        self.assertEqual(result["rows"], [])


if __name__ == "__main__":
    unittest.main()
