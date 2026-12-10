"""Kiểm thử parser metadata và payload export của PXWeb WebForms."""

import json
import unittest

from craweb.client import HttpResponse, PxWebError

from craweb.models import PxDimension, PxTableMetadata
from craweb.webform_client import (
    build_post_fields,
    metadata_from_selection_form,
    normalize_json_stat_response,
    parse_selection_form,
)


HTML = """
<head>
  <meta name="Description" content="Bảng thương mại thử nghiệm" />
</head>
<form method="post" action="./" id="aspnetForm">
  <input type="hidden" name="__VIEWSTATE" value="state" />
  <input type="hidden" name="__EVENTVALIDATION" value="validation" />
  <select name="ctl00$cboSelectLanguages">
    <option value="vi" selected="selected">Tiếng Việt</option>
    <option value="en">English</option>
  </select>
  <span id="x_ctl01_VariableTitle">Tỉnh, thành phố</span>
  <select multiple="multiple" id="x_ctl01_ValuesListBox"
      name="x$ctl01$ValuesListBox">
    <option value="0">Cả nước</option>
    <option value="1">Hà Nội</option>
  </select>
  <span id="x_ctl02_VariableTitle">Năm</span>
  <select multiple="multiple" id="x_ctl02_ValuesListBox"
      name="x$ctl02$ValuesListBox">
    <option value="0">2024</option>
    <option value="1">2025</option>
  </select>
  <select name="x$OutputFormatDropDownList">
    <option value="tableViewLayout1">Bảng</option>
    <option value="FileTypeJsonStat">JSON-stat file</option>
  </select>
  <input type="submit" name="x$ButtonViewTable" value="Tiếp tục" />
</form>
"""


class WebFormClientTests(unittest.TestCase):
    def _metadata(self) -> PxTableMetadata:
        return PxTableMetadata(
            database_id="db",
            table_id="table.px",
            title="Example",
            dimensions=(
                PxDimension("geo", "Geo", ("0", "1"), ("All", "Hanoi")),
                PxDimension("year", "Year", ("0", "1"), ("2024", "2025")),
            ),
        )

    def test_parses_webforms_controls(self) -> None:
        form = parse_selection_form(HTML)
        self.assertEqual(form.action, "./")
        self.assertEqual(form.title, "Bảng thương mại thử nghiệm")
        self.assertEqual(len(form.dimension_selects), 2)
        self.assertEqual(form.dimension_selects[0].label, "Tỉnh, thành phố")
        self.assertEqual(form.dimension_selects[0].options[1].label, "Hà Nội")

    def test_builds_metadata_without_rest_api(self) -> None:
        form = parse_selection_form(HTML)
        metadata = metadata_from_selection_form(form, "Thương mại", "V08.02.px")

        self.assertEqual(metadata.title, "Bảng thương mại thử nghiệm")
        self.assertEqual(metadata.total_cells, 4)
        self.assertEqual(metadata.dimensions[0].code, "Tỉnh, thành phố")
        self.assertEqual(metadata.dimensions[0].value_texts[1], "Hà Nội")
        self.assertTrue(metadata.dimensions[1].is_time)

    def test_rejects_page_without_metadata_title(self) -> None:
        form = parse_selection_form(HTML.replace(
            '<meta name="Description" content="Bảng thương mại thử nghiệm" />',
            "",
        ))

        with self.assertRaisesRegex(PxWebError, "metadata description"):
            metadata_from_selection_form(form, "db", "table.px")

    def test_builds_repeated_dimension_fields(self) -> None:
        form = parse_selection_form(HTML)
        fields = build_post_fields(
            form,
            self._metadata(),
            {"geo": ("0", "1"), "year": ("1",)},
            response_format="json-stat2",
            language="vi",
        )
        self.assertEqual(fields.count(("x$ctl01$ValuesListBox", "0")), 1)
        self.assertEqual(fields.count(("x$ctl01$ValuesListBox", "1")), 1)
        self.assertIn(("x$ctl02$ValuesListBox", "1"), fields)
        self.assertIn(("x$OutputFormatDropDownList", "FileTypeJsonStat"), fields)
        self.assertIn(("x$ButtonViewTable", "Tiếp tục"), fields)

    def test_removes_nul_and_validates_json_stat_value_count(self) -> None:
        document = {
            "dataset": {
                "dimension": {
                    "geo": {
                        "label": "Geography",
                        "category": {
                            "index": {"VN": 0, "HN": 1},
                            "label": {"VN": "Việt Nam", "HN": "Hà Nội"},
                        },
                    },
                    "id": ["geo"],
                    "size": [2],
                    "role": {},
                },
                "value": [1, 2],
            }
        }
        response = HttpResponse(
            body=json.dumps(document, ensure_ascii=False).encode("utf-8") + b"\x00",
            content_type="application/json",
            status_code=200,
        )
        normalized = normalize_json_stat_response(response, expected_cells=2)
        self.assertFalse(normalized.body.endswith(b"\x00"))


if __name__ == "__main__":
    unittest.main()
