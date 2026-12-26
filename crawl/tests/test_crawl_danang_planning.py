"""Kiểm thử offline metadata, ID, GeoJSON và kiểm tra thiếu/trùng batch."""

import importlib.util
from pathlib import Path
import unittest

SPEC = importlib.util.spec_from_file_location(
    "planning", Path(__file__).resolve().parents[1] / "scripts" / "crawl_danang_planning.py"
)
planning = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(planning)


def polygon(oid):
    return {
        "type": "Feature",
        "properties": {"OBJECTID": oid, "MaLoaiPolygon": "A"},
        "geometry": {"type": "Polygon", "coordinates": [[
            [108.1, 16.0], [108.2, 16.0], [108.2, 16.1], [108.1, 16.0]
        ]]},
    }


def collection(*features):
    return {"type": "FeatureCollection", "features": list(features)}


class TestPlanning(unittest.TestCase):
    def test_metadata(self):
        self.assertEqual(planning.layer_info({
            "id": 5, "geometryType": "esriGeometryPolygon", "capabilities": "Map,Query",
            "fields": [{"name": "OBJECTID", "type": "esriFieldTypeOID"}],
            "maxRecordCount": 1000,
        }, 5), ("OBJECTID", 1000))

    def test_phase2_paths_preserve_phase1(self):
        self.assertEqual(planning.default_output([5, 8]), planning.OUT)
        phase2 = planning.default_output([6, 7])
        self.assertNotEqual(phase2, planning.OUT)
        self.assertEqual(phase2, planning.default_output([7, 6, 6]))
        self.assertEqual(phase2.name, "danang-planning-staging-layers-6-7")

    def test_phase2_metadata(self):
        for layer, kind in [(6, "subdivision_land_use"), (7, "detailed_project_boundary")]:
            self.assertEqual(planning.LAYERS[layer], kind)
            self.assertEqual(planning.layer_info({
                "id": layer, "geometryType": "esriGeometryPolygon",
                "capabilities": "Map,Query",
                "supportedQueryFormats": "JSON, geoJSON",
                "fields": [{"name": "FID", "type": "esriFieldTypeOID"}],
                "maxRecordCount": 1000,
            }, layer), ("FID", 1000))

    def test_phase3_path_and_kind(self):
        self.assertEqual(planning.LAYERS[4], "detailed_land_use")
        self.assertEqual(planning.default_output([4]).name, "danang-planning-staging-layers-4")

    def test_missing_polygon_record_is_flagged_without_losing_id(self):
        item = polygon(2)
        item["geometry"]["coordinates"] = []
        issues = []
        self.assertEqual(planning.validate_batch(
            collection(polygon(1), item), [1, 2], "OBJECTID", issues), 2)
        self.assertEqual(issues[0]["object_id"], 2)
        with self.assertRaises(ValueError):
            planning.validate_batch(collection(item), [2], "OBJECTID")
        with self.assertRaises(ValueError):
            planning.validate_batch(collection(item), [2, 3], "OBJECTID", [])

    def test_bad_coordinates_still_fail_with_issue_collection(self):
        item = polygon(1)
        item["geometry"]["coordinates"][0][0] = [999000, 1800000]
        with self.assertRaises(ValueError):
            planning.validate_batch(collection(item), [1], "OBJECTID", [])

    def test_phase4_metadata_and_paths(self):
        self.assertEqual(planning.default_output([0, 1, 2, 3]).name,
                         "danang-planning-staging-layers-0-1-2-3")
        fields = [{"name": "OBJECTID", "type": "esriFieldTypeOID"}]
        for layer in (0, 1, 2):
            meta = {"id": layer, "geometryType": "esriGeometryPolyline",
                    "capabilities": "Map,Query", "fields": fields}
            self.assertEqual(planning.layer_info(meta, layer), ("OBJECTID", 1000))
            with self.assertRaises(ValueError):
                planning.layer_info({**meta, "geometryType": "esriGeometryPolygon"}, layer)
        for kind in planning.GEOMETRY_TYPES:
            self.assertEqual(planning.layer_info({
                "id": 3, "geometryType": kind, "capabilities": "Query",
                "fields": fields}, 3), ("OBJECTID", 1000))

    def test_phase4_line_and_multiline(self):
        line = [[108.1, 16.0], [108.2, 16.1]]
        for kind, coords in [("LineString", line), ("MultiLineString", [line, line])]:
            item = polygon(1)
            item["geometry"] = {"type": kind, "coordinates": coords}
            self.assertEqual(planning.validate_batch(
                collection(item), [1], "OBJECTID", geometry_type="esriGeometryPolyline"), 1)
            with self.assertRaises(ValueError):
                planning.validate_batch(collection(item), [1], "OBJECTID")

    def test_phase4_empty_line_and_bad_line(self):
        item = polygon(1)
        item["geometry"] = {"type": "LineString", "coordinates": []}
        issues = []
        self.assertEqual(planning.validate_batch(collection(item), [1], "OBJECTID",
                         issues, geometry_type="esriGeometryPolyline"), 1)
        self.assertEqual(issues[0]["object_id"], 1)
        item["geometry"]["coordinates"] = [[108.1, 16.0], [500000, 2000000]]
        with self.assertRaises(ValueError):
            planning.validate_batch(collection(item), [1], "OBJECTID", [],
                                    geometry_type="esriGeometryPolyline")

    def test_phase4_point_geometry(self):
        item = polygon(1)
        item["geometry"] = {"type": "Point", "coordinates": [108.1, 16.0]}
        self.assertEqual(planning.validate_batch(collection(item), [1], "OBJECTID",
                         geometry_type="esriGeometryPoint"), 1)
        item["geometry"] = {"type": "MultiPoint", "coordinates": [[108.1, 16.0], [108.2, 16.0]]}
        self.assertEqual(planning.validate_batch(collection(item), [1], "OBJECTID",
                         geometry_type="esriGeometryMultipoint"), 1)

    def test_batch(self):
        self.assertEqual(planning.validate_batch(collection(polygon(2), polygon(1)), [1, 2], "OBJECTID"), 2)

    def test_empty(self):
        self.assertEqual(planning.validate_batch(collection(), [], "OBJECTID"), 0)
        with self.assertRaises(ValueError):
            planning.validate_batch(collection(), [1], "OBJECTID")

    def test_duplicate_and_unexpected(self):
        for data in [collection(polygon(1), polygon(1)), collection(polygon(1), polygon(7))]:
            with self.assertRaises(ValueError):
                planning.validate_batch(data, [1, 2], "OBJECTID")

    def test_bad_geometry(self):
        item = polygon(1)
        item["geometry"]["coordinates"][0][0] = [999000, 1800000]
        with self.assertRaises(ValueError):
            planning.validate_batch(collection(item), [1], "OBJECTID")

    def test_truncated(self):
        data = collection(polygon(1))
        data["exceededTransferLimit"] = True
        with self.assertRaises(ValueError):
            planning.validate_batch(data, [1], "OBJECTID")

    def test_count_mismatch(self):
        class FakeClient:
            def get(self, path, **params):
                if params.get("returnCountOnly"):
                    return {"count": 3}, b""
                return {"objectIds": [1, 2], "objectIdFieldName": "OBJECTID"}, b""
        with self.assertRaises(ValueError):
            planning.query_ids(FakeClient(), 5, "OBJECTID")


if __name__ == "__main__":
    unittest.main()
