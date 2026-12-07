"""
Mục đích:
    Kiểm thử contract tên file và khoảng năm của pipeline CHIRPS.

Luồng xử lý:
    Tạo thư mục tạm, thêm file annual/monthly giả rồi gọi discovery và parser.

Logic lõi:
    Xác nhận chỉ file annual được nhận, đồng thời thiếu/trùng/đảo khoảng năm đều
    dừng với lỗi rõ ràng trước khi bước GIS bắt đầu.

Thư viện:
    Standard library: tempfile, unittest, pathlib.

Input/Output:
    Input: file tạm không chứa raster thật.
    Output: assertion cho trường hợp thành công, không hợp lệ và biên.

Lưu ý:
    Test này không thay thế integration test với rasterio/PostGIS.
"""

import tempfile
import unittest
from pathlib import Path

from craweb.chirps.discovery import discover_annual_rasters, parse_year_range


class ChirpsDiscoveryTests(unittest.TestCase):
    def test_discovers_annual_files_and_ignores_monthly_cogs(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / "chirps-v3.0.2020.tif").write_bytes(b"TIFF")
            (root / "chirps-v3.0.2021.cog").write_bytes(b"TIFF")
            (root / "chirps-v3.0.2021.01.cog").write_bytes(b"MONTHLY")

            rasters = discover_annual_rasters(root, (2020, 2021))

            self.assertEqual([item.year for item in rasters], [2020, 2021])
            self.assertEqual(rasters[1].path.name, "chirps-v3.0.2021.cog")

    def test_reports_missing_years(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / "chirps-v3.0.2020.tif").write_bytes(b"TIFF")

            with self.assertRaisesRegex(FileNotFoundError, "2021"):
                discover_annual_rasters(root, (2020, 2021))

    def test_rejects_duplicate_annual_files_for_same_year(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / "chirps-v3.0.2020.tif").write_bytes(b"TIFF")
            (root / "chirps-v3.0.2020.cog").write_bytes(b"TIFF")

            with self.assertRaisesRegex(ValueError, "multiple"):
                discover_annual_rasters(root, (2020,))

    def test_parses_year_range(self) -> None:
        self.assertEqual(parse_year_range("2020-2022"), (2020, 2021, 2022))
        self.assertEqual(parse_year_range("2020,2022"), (2020, 2022))

    def test_rejects_reversed_year_range(self) -> None:
        with self.assertRaises(ValueError):
            parse_year_range("2025-2020")


if __name__ == "__main__":
    unittest.main()
