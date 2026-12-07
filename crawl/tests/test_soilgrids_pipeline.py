"""
Mục đích:
    Kiểm thử discovery và phép gộp độ sâu của pipeline SoilGrids.

Luồng xử lý:
    Tạo 18 file tạm, kiểm tra discovery, thiếu file và kết quả trung bình có trọng
    số cho một tỉnh giả.

Logic lõi:
    Bảo vệ contract tên file và công thức 5/30 + 10/30 + 15/30.

Thư viện:
    Standard library: tempfile, unittest, pathlib.

Input/Output:
    Input: file giả và raw zonal values.
    Output: assertion cho success, invalid và boundary calculation.

Lưu ý:
    Không thay thế integration test với rasterio/exactextract.
"""

import tempfile
import unittest
from pathlib import Path

from craweb.soilgrids.discovery import discover_rasters, expected_filename
from craweb.soilgrids.models import DEPTHS, SOIL_PROPERTIES, BoundaryFeature
from craweb.soilgrids.pipeline import _combine_topsoil


class SoilGridsPipelineTests(unittest.TestCase):
    def test_discovers_exactly_eighteen_rasters(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            for item in SOIL_PROPERTIES:
                (root / item.code).mkdir()
                for depth in DEPTHS:
                    (root / item.code / expected_filename(item.code, depth.code)).write_bytes(b"TIF")
            self.assertEqual(len(discover_rasters(root)), 18)

    def test_reports_missing_raster(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            with self.assertRaisesRegex(FileNotFoundError, "missing 18"):
                discover_rasters(Path(directory))

    def test_combines_three_depths_by_thickness(self) -> None:
        boundary = BoundaryFeature("01", "Tỉnh A", {"type": "Polygon", "coordinates": []})
        raw = {}
        for soil_property in SOIL_PROPERTIES:
            raw[(soil_property.code, "0-5cm", "01")] = 10.0
            raw[(soil_property.code, "5-15cm", "01")] = 20.0
            raw[(soil_property.code, "15-30cm", "01")] = 30.0
        observations = _combine_topsoil(raw, [boundary])
        self.assertEqual(len(observations), 6)
        self.assertAlmostEqual(observations[0].value, 23.3333333333)


if __name__ == "__main__":
    unittest.main()
