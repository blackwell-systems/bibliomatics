# PDF preflight

Verify explicit expectations against an actual rendered PDF, independently of source verification and raster comparison. The command uses Poppler's pdfinfo, pdftotext and pdffonts on trusted PDFs; it does not require a Python runtime or a Go PDF dependency.

```bash
booktool pdf-verify --input build/book.pdf \
  --manifest metadata/pdf-checks.json --report build/pdf-light.json
```

## Expectation manifest

```json
{
  "schema_version": 1,
  "pages": 2,
  "embedded_fonts": true,
  "unicode_maps": true,
  "min_words_per_page": 1,
  "text_margin_pt": 12,
  "destinations": {"chapter-one": 1, "chapter-two": 2},
  "text": [
    {"page": 1, "text": "Chapter one"},
    {"page": 2, "text": "Chapter two"}
  ]
}
```

All fields except schema_version are optional. Page numbering is the 1-based physical PDF page index, not printed labels or Roman-numbered front matter. Set pages to zero to omit an exact-count expectation; min_words_per_page and text_margin_pt default to zero. An all-page word minimum or margin must be appropriate for covers, blanks, running headers and page numbers. Font embedding and explicit ToUnicode requirements are opt-in. ToUnicode is a PDF property, not a guarantee of correct extracted characters.

Named destinations are read from pdfinfo -dests. The manifest names must be actual renderer-emitted PDF destinations; a source anchor is not automatically a PDF destination. Required text is matched case-sensitively in whitespace-normalized extracted word order on the specified page. A numeric index phrase can be tested this way, but it does not prove that the number corresponds to a particular hyperlink destination. Test a specific index page and expected destination separately, and preserve the renderer's printed-page-label mapping.

## What the command checks

| Check | Evidence |
| --- | --- |
| Page count | pdfinfo physical page count; optional exact expectation |
| Destinations | Named destinations and explicit expected page mappings |
| Font embedding | pdffonts embedding flag, when required |
| Unicode maps | pdffonts ToUnicode flag, when required |
| Text availability | Optional minimum extractable words and page-specific expected text |
| Text bounds | pdftotext crop-box word geometry; 0.5 pt tolerance |
| Replacement characters | U+FFFD in extracted text |

It extracts word boxes in batches and bounds subprocess output. It fails on tool diagnostics, malformed output, missing expected destinations/text, or failing declared policies. It fingerprints the PDF before and after verification and rejects a changed artifact. A successful report includes the manifest, PDF SHA-256, page/font counts, named destinations, per-page word counts and findings. It can contain sensitive destination names and expectation text: keep private book artifacts private.

## Limits

PDF text extraction may omit wholly clipped or unextractable content, and extraction order can differ from visual order. Bounding boxes cannot identify every clipping, overlap or layout defect. Replacement-character detection cannot prove that a glyph is visually present; a missing glyph might extract as a valid character. The command does not inspect every link annotation, remote destination, figure boundary, font licensing requirement, printed page label, accessibility property or semantic equivalence of editions. Those remain separate verification and editorial gates.

Use approved-baseline [visual comparison](rendering.md) in addition to PDF preflight. The dashboard recognizes pdf-light.json and pdf-dark.json separately; an absent report remains not-run. It checks report accounting but does not rerun Poppler or establish freshness.

The native suite generates a self-contained two-page PDF and exercises real Poppler success and failure cases, including wrong page counts, incorrect or absent destinations, wrong page text, font-policy violations and word margins. No private book is used. CI requires Poppler; local unit tests skip the integration test if it is unavailable.
