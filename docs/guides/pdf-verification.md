# PDF preflight

Verify explicit expectations against an actual rendered PDF, independently of source verification and raster comparison. The command uses Poppler's pdfinfo, pdftotext and pdffonts on trusted PDFs, and qpdf 11+ for opt-in internal-link inspection; it does not require a Python runtime or a Go PDF dependency.

```bash
bibliomatics pdf-verify --input build/book.pdf \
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

Named destinations are read from pdfinfo -dests, including a renderer-emitted empty document-root name when present. Expected named targets must still be nonempty. Top-level destination expectations still use exact renderer-emitted names. Print-index entries can opt into source-anchor resolution as described below. Required text is matched case-sensitively in whitespace-normalized extracted word order on the specified page. For numeric index entries, prefer the dedicated reconciliation below.

### Intentional bleed

The text-bounds check flags every extracted word box that extends past `text_margin_pt` (with a 0.5 pt tolerance). Display type that intentionally bleeds, such as a large decorative chapter numeral, produces a finding even at a zero margin. Declare each intentional case explicitly:

```json
"text_bounds_exemptions": [
  {"page": 1, "text": "1"}
]
```

An exemption matches out-of-bounds words on one physical page whose extracted text equals `text` exactly (a single word, no surrounding whitespace). Other words on that page, and the same text on other pages, are still checked. Exemptions do not affect word counts, expected text or any other rule. An exemption that matches nothing is not an error. The report records the number of excused word boxes in `text_bounds_exempted`, and report decoding rejects a nonzero count when the manifest declares no exemptions. Because pages are physical indexes, review exemptions when pagination changes.

### Intentional replacement characters

Every U+FFFD in extracted text is a `replacement-character` finding, because it usually means a missing glyph mapping. A document about Unicode or decoder error handling may show the character on purpose. Declare each intended occurrence:

```json
"replacement_character_exemptions": [
  {"page": 12, "text": "\ufffd,"}
]
```

An exemption matches extracted words on one physical page whose text equals `text` exactly; the text must be a single word containing U+FFFD. Other words on that page, and the same text on other pages, are still checked. The report records the number of excused characters in `replacement_characters_exempted`, and report decoding rejects a nonzero count when the manifest declares no exemptions. Review exemptions when pagination changes.

### Blank pages

Books often leave a page fully blank, such as a verso before a recto chapter opener. For each page without extractable words, Poppler's word-box extraction writes `no word list` to stderr. The verifier accepts exactly that line from word-box extraction, and only when the same extraction contains at least as many pages without words; any other diagnostic still fails. The report records the count in `empty_page_diagnostics`, and report decoding rejects a count larger than the number of pages with zero words. Blank pages remain visible through `words_per_page`, and `min_words_per_page` still flags them through the ordinary word-count rule. Edition comparison applies the same rule to its extraction.

### Over-length destination names

The PDF specification limits name tokens to 127 bytes. Some renderers exceed it: Vivliostyle names each destination after the served preview URL (`viv-id-http:003a:002f:002flocalhost:...:0023<anchor>`), which uses about 100 bytes before the anchor, so any anchor over about 27 characters produces an over-length name. Poppler still reads these destinations but writes `Syntax Error (offset): Warning: name token is longer than what the specification says it can be` to stderr. By default the verifier rejects any tool diagnostic, so such a PDF fails before any check runs.

Set `"tolerate_long_names": true` to accept that exact warning from Poppler. With this option, stderr is accepted only if every line is that warning and the tool exited successfully. Any other diagnostic, mixed with it or not, still fails. qpdf diagnostics are never tolerated. The report records the number of tolerated warnings in `long_name_diagnostics`, and report decoding rejects a nonzero count when the manifest did not opt in. To avoid the warning instead, keep the served preview path short and anchors bounded.

## Internal links

Set `"internal_links": true` to inspect PDF page annotation arrays using qpdf JSON version 2 (qpdf 11 or later). Optionally set `"min_internal_links": 1` or another known minimum to detect loss of internal links.

Named destinations and explicit local page destinations (direct `/Dest` or `/GoTo` actions) must resolve to a page in the current PDF. Unsupported destination forms, unknown or chained link actions, and missing targets fail verification. URI and remote/embedded-document actions are counted as external, never opened or claimed reachable. This is a target-resolution check, not validation of link hitboxes, accessibility, URI validity or intended semantics. The command fails if qpdf is absent when requested, if it reports diagnostics, or if its JSON is malformed. See [qpdf JSON format](https://qpdf.readthedocs.io/en/stable/json.html).

## Numeric print-index reconciliation

Add the following optional fields to the same manifest:

```json
{
  "internal_links": true,
  "min_internal_links": 2,
  "print_index": {
    "first_numbered_page": 5,
    "first_label": 1,
    "columns": [
      {"x_pt": 30, "width_pt": 220},
      {"x_pt": 260, "width_pt": 220}
    ],
    "entries": [
      {"page": 200, "column": 0, "term": "Reader",
       "destinations": ["tbk-index-occurrence-1", "tbk-index-occurrence-5"]},
      {"page": 200, "column": 1, "term": "Writer",
       "destinations": ["tbk-index-occurrence-9"]}
    ]
  }
}
```

Each entry names actual renderer-emitted destinations in the index's reference order. The checker resolves them to physical PDF pages and computes printed labels using `first_label + physical_page - first_numbered_page`. It compares the exact ordered list with the numbers extracted from the declared index page and column. Repeated page labels are retained because separate occurrence targets can fall on the same page. Missing, incorrect, extra or ambiguous numeric rows are findings. The report includes expected and actual numbers for each entry.

Columns are optional, zero-based, nonoverlapping horizontal extraction regions in 72-dpi PDF points, measured from the left crop-box edge. Without columns, extract the entire page. By default, every configured entry must fit on a single extracted line of the form `Term 12, 15, 15` or `Term, 12, 15, 15` (the bundled print-index CSS uses the comma separator). Ranges, Roman-numeral or noncontiguous numbering, automatic discovery of index entries, and automatic selection of index pages/columns are not supported. Choose the layout and numbering contract explicitly; this check does not independently prove printed labels or associate each printed number with the particular link annotation over that number.

### Opt-in index formats and source anchors

For labelled index rows, use per-entry `separator` (colon, comma or space), `reference_label` (one literal token, for example `p.`), and `allow_wrapped`. A continuation must be adjacent in the same extraction region, separated by an explicit comma, or complete a split reference label. Blank lines, missing separators, malformed numbers, duplicate entries and ambiguous extraction fail. For multi-column layouts declare explicit nonoverlapping column regions. This is not a general page-layout reconstruction.

```json
{
  "first_numbered_page": 1,
  "first_label": 1,
  "destination_mode": "source-anchor",
  "require_ascending": true,
  "entries": [
    {"page": 8, "term": "Widgets", "separator": ":",
     "reference_label": "p.", "allow_wrapped": true,
     "destinations": ["widgets-intro", "widgets-cost"]}
  ]
}
```

The opt-in source-anchor mode accepts exact anchor names and the decoded URL fragment of the known Vivliostyle `viv-id-` destination namespace. A source ID must match exactly one destination, including when multiple candidates land on the same page; missing or ambiguous names fail. Other renderer name formats remain exact-only. The report records resolved destination names in source reference order. `require_ascending` requires nondecreasing printed labels (equal labels remain valid). The verifier does not sort the expected or actual lists, deduplicate occurrences, or rewrite a rendered index. Report decoding rechecks resolution, order and labels against the recorded destination map.

See [print indexing](print-index.md) for exporting the exact generated destination names from the Asciidoctor HTML converter.

## What the command checks

| Check | Evidence |
| --- | --- |
| Page count | pdfinfo physical page count; optional exact expectation |
| Destinations | Named destinations and explicit expected page mappings |
| Font embedding | pdffonts embedding flag, when required |
| Unicode maps | pdffonts ToUnicode flag, when required |
| Text availability | Optional minimum extractable words and page-specific expected text |
| Text bounds | pdftotext crop-box word geometry; 0.5 pt tolerance; optional explicit per-page exemptions |
| Replacement characters | U+FFFD in extracted text; optional explicit per-page exemptions |
| Internal link targets | qpdf annotation object graph and named destination map, when enabled |
| Printed index numbers | Destination-derived decimal labels compared with declared extracted rows, when enabled |

It extracts word boxes in batches and bounds subprocess output. It fails on tool diagnostics (except blank-page `no word list` lines explained by empty pages, and over-length name warnings when `tolerate_long_names` is set), malformed output, missing expected destinations/text, or failing declared policies. It fingerprints the PDF before and after verification and rejects a changed artifact. A successful report includes the manifest, PDF SHA-256, page/font counts, named destinations, per-page word counts and findings. It can contain sensitive destination names and expectation text: keep private book artifacts private.

## Review one entry across reading themes

When one entry is rendered in several reading themes, `pdf-review` runs the mechanical review checks across all of them. It produces one advisory report:

```bash
bibliomatics pdf-review --manifest build/review/chapter.json --report build/review/chapter-review.json
```

```json
{
  "schema_version": 1,
  "themes": [{"name": "light", "pdf": "build/chapter-light.pdf"}, {"name": "dark", "pdf": "build/chapter-dark.pdf"}],
  "links": true,
  "raw_id_pattern": "\\b(?:sec|fig|listing)-[a-z0-9-]+\\b",
  "expected_text": ["Read-only"],
  "destination_mode": "source-anchor"
}
```

**What it checks:**
- **Parity:** page count, page sizes, destinations and per-page text match the first theme, so that only colors differ.
- **Links:** unresolved internal links, with external links counted by host.
- **Raw IDs:** anchor-shaped IDs leaking into text.
- **Expected text:** required terms, matched across line breaks and hyphenation.
- **Print index:** index pages, in the print-index format above.

**How it reports:**
- A problem seen identically in several themes is reported once, listing those themes.
- Checks you did not configure are reported as `not-configured`, never as passing.
- It exits 0 with findings unless `--gate` is given.

**Options:**
- `destination_mode: "source-anchor"` is for renderers that write a per-render file name into destination names, such as Vivliostyle's `viv-id-` names.
- `tolerate_long_names` works as above.

See the [CLI reference](../reference/cli.md#review-one-entry-across-reading-themes) for every field and limit.

## Limits

PDF text extraction may omit wholly clipped or unextractable content, and extraction order can differ from visual order. Bounding boxes cannot identify every clipping, overlap or layout defect. Replacement-character detection cannot prove that a glyph is visually present; a missing glyph might extract as a valid character. The command does not verify remote destination reachability, link placement, every possible PDF action, figure boundary, font licensing requirement, printed page label, accessibility property or semantic equivalence of editions. Those remain separate verification and editorial gates.

Use approved-baseline [visual comparison](rendering.md) in addition to PDF preflight. The dashboard recognizes pdf-light.json and pdf-dark.json separately; an absent report remains not-run. It checks report accounting but does not rerun Poppler or establish freshness.

The native suite generates a self-contained two-page PDF and exercises real Poppler success and failure cases, including wrong page counts, incorrect or absent destinations, wrong page text, font-policy violations and word margins. No private book is used. The native suite also generates a three-page PDF with named and direct internal links, external annotations and a two-column index, then verifies incorrect numbers and missing targets. CI requires Poppler and qpdf; local integration tests skip if the required tools are unavailable.
