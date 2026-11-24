import unittest

from craweb.client import HttpResponse

from craweb.models import PxDimension, PxTableMetadata
from craweb.webform_client import (
    build_post_fields,
    normalize_json_stat_response,
    parse_selection_form,
)


HTML = """
<form method="post" action="./" id="aspnetForm">
  <input type="hidden" name="__VIEWSTATE" value="state" />
  <input type="hidden" name="__EVENTVALIDATION" value="validation" />
  <select name="ctl00$cboSelectLanguages">
    <option value="vi" selected="selected">Tiếng Việt</option>
    <option value="en">English</option>
  </select>
  <select multiple="multiple" name="x$ctl01$ValuesListBox">
    <option value="0">Cả nước</option>
    <option value="1">Hà Nội</option>
  </select>
  <select multiple="multiple" name="x$ctl02$ValuesListBox">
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
        self.assertEqual(len(form.dimension_selects), 2)
        self.assertEqual(form.dimension_selects[0].options[1].label, "Hà Nội")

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
        response = HttpResponse(
            body=b'{"dataset":{"value":[1,2]}}\x00',
            content_type="application/json",
            status_code=200,
        )
        normalized = normalize_json_stat_response(response, expected_cells=2)
        self.assertEqual(normalized.body, b'{"dataset":{"value":[1,2]}}')


if __name__ == "__main__":
    unittest.main()
