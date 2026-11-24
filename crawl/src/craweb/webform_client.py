from __future__ import annotations

import http.cookiejar
import json
import math
import re
import time
import urllib.error
import urllib.parse
import urllib.request
from dataclasses import dataclass
from html.parser import HTMLParser

from craweb.client import HttpResponse, PxWebError
from craweb.config import Settings
from craweb.models import PxTableMetadata
from craweb.jsonstat_response import normalize_json_stat_response

WEBFORM_FORMATS = {
    "json": "FileTypeJsonStat",
    "json-stat": "FileTypeJsonStat",
    "json-stat2": "FileTypeJsonStat",
    "csv": "FileTypeCsvWithHeadingAndComma",
    "px": "FileTypePX",
    "xlsx": "FileTypeExcelX",
}


@dataclass(frozen=True)
class FormOption:
    value: str
    label: str
    selected: bool = False


@dataclass(frozen=True)
class FormSelect:
    name: str
    options: tuple[FormOption, ...]

    def default_value(self) -> str | None:
        for option in self.options:
            if option.selected:
                return option.value
        return self.options[0].value if self.options else None


@dataclass(frozen=True)
class SelectionForm:
    action: str
    hidden_fields: tuple[tuple[str, str], ...]
    selects: tuple[FormSelect, ...]
    submit_controls: tuple[tuple[str, str], ...]

    @property
    def dimension_selects(self) -> tuple[FormSelect, ...]:
        return tuple(
            item for item in self.selects if item.name.endswith("$ValuesListBox")
        )


class _SelectionFormParser(HTMLParser):
    def __init__(self) -> None:
        super().__init__(convert_charrefs=True)
        self.in_form = False
        self.action = ""
        self.hidden_fields: list[tuple[str, str]] = []
        self.selects: list[FormSelect] = []
        self.submit_controls: list[tuple[str, str]] = []
        self._select_name: str | None = None
        self._select_options: list[FormOption] = []
        self._option_value: str | None = None
        self._option_selected = False
        self._option_text: list[str] = []

    @staticmethod
    def _attrs(attrs: list[tuple[str, str | None]]) -> dict[str, str]:
        return {key.lower(): value or "" for key, value in attrs}

    def handle_starttag(
        self, tag: str, attrs: list[tuple[str, str | None]]
    ) -> None:
        values = self._attrs(attrs)
        if tag == "form" and values.get("id") == "aspnetForm":
            self.in_form = True
            self.action = values.get("action", "")
            return
        if not self.in_form:
            return
        if tag == "input":
            name = values.get("name")
            input_type = values.get("type", "text").lower()
            if name and input_type == "hidden":
                self.hidden_fields.append((name, values.get("value", "")))
            elif name and input_type == "submit":
                self.submit_controls.append((name, values.get("value", "")))
        elif tag == "select":
            self._select_name = values.get("name") or None
            self._select_options = []
        elif tag == "option" and self._select_name:
            self._option_value = values.get("value", "")
            self._option_selected = "selected" in values
            self._option_text = []

    def handle_data(self, data: str) -> None:
        if self._option_value is not None:
            self._option_text.append(data)

    def handle_endtag(self, tag: str) -> None:
        if tag == "option" and self._option_value is not None:
            self._select_options.append(
                FormOption(
                    value=self._option_value,
                    label="".join(self._option_text).strip(),
                    selected=self._option_selected,
                )
            )
            self._option_value = None
            self._option_selected = False
            self._option_text = []
        elif tag == "select" and self._select_name:
            self.selects.append(
                FormSelect(self._select_name, tuple(self._select_options))
            )
            self._select_name = None
            self._select_options = []
        elif tag == "form" and self.in_form:
            self.in_form = False


def parse_selection_form(html: str) -> SelectionForm:
    parser = _SelectionFormParser()
    parser.feed(html)
    form = SelectionForm(
        action=parser.action,
        hidden_fields=tuple(parser.hidden_fields),
        selects=tuple(parser.selects),
        submit_controls=tuple(parser.submit_controls),
    )
    if not form.hidden_fields or not form.dimension_selects:
        raise PxWebError("PXWeb selection form was not found or has changed")
    return form


def resolve_webform_format(response_format: str) -> str:
    if response_format.startswith("FileType"):
        return response_format
    try:
        return WEBFORM_FORMATS[response_format.lower()]
    except KeyError as error:
        supported = ", ".join(sorted(WEBFORM_FORMATS))
        raise ValueError(
            f"unsupported WebForms format {response_format!r}; use: {supported}"
        ) from error


def build_post_fields(
    form: SelectionForm,
    metadata: PxTableMetadata,
    selections: dict[str, tuple[str, ...]],
    *,
    response_format: str,
    language: str,
) -> list[tuple[str, str]]:
    dimension_selects = form.dimension_selects
    if len(dimension_selects) != len(metadata.dimensions):
        raise PxWebError(
            "dimension count differs between API metadata and PXWeb form: "
            f"{len(metadata.dimensions)} != {len(dimension_selects)}"
        )

    fields = list(form.hidden_fields)
    controlled_names = {item.name for item in dimension_selects}
    output_value = resolve_webform_format(response_format)
    output_select: FormSelect | None = None

    for select in form.selects:
        available = {option.value for option in select.options}
        if output_value in available:
            output_select = select
            controlled_names.add(select.name)
            continue
        if select.name in controlled_names:
            continue
        default = select.default_value()
        if select.name.endswith("$cboSelectLanguages"):
            default = language
        if default is not None:
            fields.append((select.name, default))

    if output_select is None:
        raise PxWebError(
            f"output format {output_value!r} is not offered by the PXWeb form"
        )

    for dimension, select in zip(metadata.dimensions, dimension_selects):
        requested = selections.get(dimension.code)
        if not requested:
            raise PxWebError(f"no values selected for dimension {dimension.code!r}")
        available = {option.value for option in select.options}
        unknown = [value for value in requested if value not in available]
        if unknown:
            raise PxWebError(
                f"form does not contain values {unknown!r} for {dimension.code!r}"
            )
        fields.extend((select.name, value) for value in requested)

    fields.append((output_select.name, output_value))
    try:
        submit = next(
            item for item in form.submit_controls if item[0].endswith("$ButtonViewTable")
        )
    except StopIteration as error:
        raise PxWebError("PXWeb continue button was not found") from error
    fields.append(submit)
    return fields


class PxWebFormClient:
    """Exports observations through PXWeb's ASP.NET WebForms UI."""

    def __init__(self, settings: Settings | None = None) -> None:
        self.settings = settings or Settings.from_env()
        self._cookies = http.cookiejar.CookieJar()
        self._opener = urllib.request.build_opener(
            urllib.request.HTTPCookieProcessor(self._cookies)
        )
        self._last_request_at = 0.0

    def page_url(self, database_id: str, table_id: str) -> str:
        quote = lambda value: urllib.parse.quote(value, safe="")
        return "/".join(
            (
                self.settings.web_base_url,
                quote(self.settings.language),
                quote(database_id),
                quote(database_id),
                quote(table_id),
                "",
            )
        )

    def _respect_rate_limit(self) -> None:
        elapsed = time.monotonic() - self._last_request_at
        remaining = self.settings.min_interval_seconds - elapsed
        if remaining > 0:
            time.sleep(remaining)

    def _open(self, request: urllib.request.Request) -> HttpResponse:
        self._respect_rate_limit()
        try:
            with self._opener.open(
                request, timeout=self.settings.timeout_seconds
            ) as response:
                result = HttpResponse(
                    body=response.read(),
                    content_type=response.headers.get(
                        "Content-Type", "application/octet-stream"
                    ),
                    status_code=response.status,
                )
        except urllib.error.HTTPError as error:
            detail = error.read(500).decode("utf-8", "replace")
            raise PxWebError(
                f"{request.method} {request.full_url} returned HTTP "
                f"{error.code}: {detail}"
            ) from error
        except (urllib.error.URLError, TimeoutError, OSError) as error:
            raise PxWebError(
                f"{request.method} {request.full_url} failed: {error}"
            ) from error
        finally:
            self._last_request_at = time.monotonic()
        return result

    def fetch_data(
        self,
        database_id: str,
        table_id: str,
        metadata: PxTableMetadata,
        selections: dict[str, tuple[str, ...]],
        response_format: str = "json-stat2",
    ) -> HttpResponse:
        page_url = self.page_url(database_id, table_id)
        page_request = urllib.request.Request(
            page_url,
            headers={
                "Accept": "text/html,application/xhtml+xml",
                "User-Agent": self.settings.user_agent,
            },
            method="GET",
        )
        page = self._open(page_request)
        html = page.body.decode("utf-8-sig", "replace")
        form = parse_selection_form(html)
        fields = build_post_fields(
            form,
            metadata,
            selections,
            response_format=response_format,
            language=self.settings.language,
        )
        body = urllib.parse.urlencode(fields).encode("utf-8")
        action_url = urllib.parse.urljoin(page_url, form.action or "./")
        post_request = urllib.request.Request(
            action_url,
            data=body,
            headers={
                "Accept": "application/json,text/csv,application/octet-stream,*/*",
                "Content-Type": "application/x-www-form-urlencoded",
                "Referer": page_url,
                "User-Agent": self.settings.user_agent,
            },
            method="POST",
        )
        response = self._open(post_request)
        if "text/html" in response.content_type.lower():
            text = response.body.decode("utf-8-sig", "replace")
            title = re.search(r"<title[^>]*>(.*?)</title>", text, re.I | re.S)
            detail = re.sub(r"\s+", " ", title.group(1)).strip() if title else "HTML page"
            raise PxWebError(
                "PXWeb form returned HTML instead of an export file: " + detail
            )
        if resolve_webform_format(response_format) == "FileTypeJsonStat":
            expected_cells = math.prod(
                len(values) for values in selections.values()
            )
            response = normalize_json_stat_response(
                response,
                expected_cells,
            )

        return response
