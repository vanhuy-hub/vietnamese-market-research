"""Extract a text-layer PDF page by page with PyMuPDF (no OCR)."""

import argparse
import hashlib
import json
from datetime import datetime, timezone
from pathlib import Path

import pymupdf


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("pdf", type=Path)
    parser.add_argument("output", type=Path)
    parser.add_argument("--additional-pdf", type=Path, action="append", default=[])
    parser.add_argument("--allow-no-text-page", type=int, action="append", default=[])
    args = parser.parse_args()

    reports = []
    texts = []
    source_parts = []
    for pdf_path in [args.pdf, *args.additional_pdf]:
        with pymupdf.open(pdf_path) as document:
            if len(document) == 0:
                parser.error(f"PDF has no pages: {pdf_path}")
            source_parts.append({
                "source_file": pdf_path.name,
                "source_sha256": hashlib.sha256(pdf_path.read_bytes()).hexdigest(),
                "first_page": len(texts) + 1,
                "page_count": len(document),
            })
            for source_page, page in enumerate(document, 1):
                raw = page.get_text(sort=False)
                text = "\n".join(" ".join(line.split()) for line in raw.splitlines()).strip()
                if text:
                    text += "\n"
                texts.append(text)
                count = len(text.strip())
                reports.append({
                    "page": len(texts), "source_page": source_page, "source_file": pdf_path.name,
                    "method": "pymupdf_native" if count else "verified_no_text",
                    "native_chars": count, "final_chars": count, "native_needs_ocr": False,
                })
    missing = {report["page"] for report in reports if not report["final_chars"]}
    if set(args.allow_no_text_page) != missing or len(missing) == len(texts):
        parser.error(f"no-text pages: {sorted(missing)}; verify the rendered pages before allowing them")

    target = args.output / "final"
    target.mkdir(parents=True, exist_ok=True)
    expected = {f"page-{i:04}.txt" for i in range(1, len(texts)+1)}
    stale = sorted(path.name for path in target.glob("*.txt") if path.name not in expected)
    if stale:
        parser.error(f"existing output contains extra text files: {stale}")
    for index, text in enumerate(texts, 1):
        (target / f"page-{index:04}.txt").write_text(text, encoding="utf-8")
    manifest = {
        "source_file": args.pdf.name,
        "source_sha256": hashlib.sha256(args.pdf.read_bytes()).hexdigest(),
        "page_count": len(texts),
        "generated_at": datetime.now(timezone.utc).isoformat(),
        "pages": reports,
    }
    if len(source_parts) > 1:
        manifest["source_parts"] = source_parts
        # There is no single PDF hash for a multipart extraction.
        manifest.pop("source_sha256")
    (args.output / "manifest.json").write_text(
        json.dumps(manifest, ensure_ascii=False, indent=2) + "\n", encoding="utf-8",
    )
    print(f"Extracted {len(texts) - len(missing)}/{len(texts)} pages with native text: {args.output}")


if __name__ == "__main__":
    main()
