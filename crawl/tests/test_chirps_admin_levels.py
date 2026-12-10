"""Tests for province/ward contracts in the CHIRPS Silver pipeline."""

from __future__ import annotations

import csv
import sys
import tempfile
import unittest
from pathlib import Path


ROOT = Path(__file__).resolve().parents[1]
SRC = ROOT / "src"
if str(SRC) not in sys.path:
    sys.path.insert(0, str(SRC))


from craweb.chirps.models import AnnualObservation  # noqa: E402
from craweb.chirps.raster import _is_missing_zonal_value  # noqa: E402
from craweb.chirps.pipeline import (  # noqa: E402
    PipelineOptions,
    _validate_options,
    _write_observations_csv,
)


class ChirpsAdminLevelTests(unittest.TestCase):
    def test_exactextract_nan_is_missing_coverage(self) -> None:
        self.assertTrue(_is_missing_zonal_value(None))
        self.assertTrue(_is_missing_zonal_value(float("nan")))
        self.assertFalse(_is_missing_zonal_value(0.0))
        self.assertFalse(_is_missing_zonal_value(1250.5))

    def test_ward_observation_writes_geo_level_three(self) -> None:
        observation = AnnualObservation(
            source_batch=1,
            source_row_index=0,
            admin_area_id=49,
            admin_level=3,
            geo_code="00592",
            geo_name="Từ Liêm",
            year=2025,
            value_mm=1750.25,
            status="",
            valid_area_m2=10_000.0,
            coverage_ratio=1.0,
            valid_pixel_equivalent=0.5,
            source_file="chirps-v3.0.2025.tif",
            spatial_resolution="0.05000000_degree",
        )

        with tempfile.TemporaryDirectory() as directory:
            output = Path(directory) / "observations.csv"
            _write_observations_csv(
                output,
                [observation],
                "vn_admin_2025_34",
            )
            with output.open(encoding="utf-8", newline="") as file:
                row = next(csv.DictReader(file))

        self.assertEqual(row["admin_area_id"], "49")
        self.assertEqual(row["geo_level"], "3")
        self.assertEqual(row["geo_code"], "00592")

    def test_no_coverage_is_written_as_null_not_zero(self) -> None:
        observation = AnnualObservation(
            source_batch=1,
            source_row_index=0,
            admin_area_id=99,
            admin_level=3,
            geo_code="09999",
            geo_name="Xã đảo",
            year=2025,
            value_mm=None,
            status="no_coverage",
            valid_area_m2=0.0,
            coverage_ratio=0.0,
            valid_pixel_equivalent=0.0,
            source_file="chirps-v3.0.2025.tif",
            spatial_resolution="0.05000000_degree",
        )

        with tempfile.TemporaryDirectory() as directory:
            output = Path(directory) / "observations.csv"
            _write_observations_csv(
                output,
                [observation],
                "vn_admin_2025_34",
            )
            with output.open(encoding="utf-8", newline="") as file:
                row = next(csv.DictReader(file))

        self.assertEqual(row["value"], "")
        self.assertEqual(row["status"], "no_coverage")

    def test_pipeline_rejects_unsupported_admin_level(self) -> None:
        options = PipelineOptions(
            input_dir=Path("input"),
            output_root=Path("output"),
            years=(2025,),
            database_url="postgres://example",
            admin_level=2,
            expected_area_count=1,
        )

        with self.assertRaisesRegex(ValueError, "must be 1 or 3"):
            _validate_options(options)


if __name__ == "__main__":
    unittest.main()
