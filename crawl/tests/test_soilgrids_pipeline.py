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
import json
from pathlib import Path

from craweb.soilgrids.discovery import discover_rasters, expected_filename
from craweb.soilgrids.models import DEPTHS, SOIL_PROPERTIES, BoundaryFeature
from craweb.soilgrids.boundaries import load_boundaries
from craweb.soilgrids.pipeline import _combine_topsoil
from craweb.soilgrids.raster import _is_missing_zonal_value


class SoilGridsPipelineTests(unittest.TestCase):
    def test_exactextract_nan_is_missing_soil_coverage(self) -> None:
        self.assertTrue(_is_missing_zonal_value(None))
        self.assertTrue(_is_missing_zonal_value(float("nan")))
        self.assertFalse(_is_missing_zonal_value(0.0))
        self.assertFalse(_is_missing_zonal_value(125.5))

    def test_boundary_loader_rejects_unreplaced_snapshot_placeholder(self) -> None:
        with self.assertRaisesRegex(ValueError, "still contains a placeholder"):
            load_boundaries(Path("data/<ward-snapshot>/boundaries.geojson"), 3321, 3)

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

    def test_combines_ward_and_preserves_admin_level(self) -> None:
        boundary = BoundaryFeature(
            "00592",
            "Từ Liêm",
            {"type": "Polygon", "coordinates": []},
            3,
        )
        raw = {}
        for soil_property in SOIL_PROPERTIES:
            for depth in DEPTHS:
                raw[(soil_property.code, depth.code, "00592")] = 10.0

        observations = _combine_topsoil(raw, [boundary])

        self.assertEqual(observations[0].admin_level, 3)
        self.assertEqual(observations[0].status, "")

    def test_missing_ward_coverage_stays_null(self) -> None:
        boundary = BoundaryFeature(
            "09999",
            "Xã đảo",
            {"type": "Polygon", "coordinates": []},
            3,
        )
        raw = {}
        for soil_property in SOIL_PROPERTIES:
            for depth in DEPTHS:
                raw[(soil_property.code, depth.code, "09999")] = None

        observations = _combine_topsoil(raw, [boundary])

        self.assertIsNone(observations[0].value)
        self.assertEqual(observations[0].status, "no_coverage")

    def test_boundary_loader_requires_matching_admin_level(self) -> None:
        payload = {
            "type": "FeatureCollection",
            "features": [
                {
                    "type": "Feature",
                    "properties": {
                        "geo_code": "00592",
                        "geo_name": "Từ Liêm",
                        "admin_level": 3,
                    },
                    "geometry": {"type": "Polygon", "coordinates": []},
                }
            ],
        }
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "boundaries.geojson"
            path.write_text(json.dumps(payload), encoding="utf-8")
            boundaries = load_boundaries(path, 1, 3)
            self.assertEqual(boundaries[0].admin_level, 3)
            with self.assertRaisesRegex(ValueError, "expected 1"):
                load_boundaries(path, 1, 1)


if __name__ == "__main__":
    unittest.main()
