# Paged-media index

The inline print index complements the metadata glossary, subject, package and API indexes. It follows the established Asciidoctor and CSS paged-media method: mark terms in prose, insert unique anchors at the marked positions, group the first occurrence of each case-insensitive term in each section, sort the terms, and append linked index entries. In standalone HTML the index section goes
inside the content container (`#content`), just before it closes, with or
without a footer (`nofooter`); in embedded output it is appended.

Use visible `((term))` and hidden `(((term)))` AsciiDoc markers in body prose. As in the original technique, multi-level index terms are currently grouped by their first term. Use explicit metadata indexes for separate API names, glossary definitions, or subject relationships.

Load the HTML5 converter extension:

    asciidoctor -r /path/to/print_index.rb -b html5 book.adoc

Include the extracted print_index.css after the consumer's layout stylesheet. Vivliostyle computes printed page numbers from the anchor targets using `target-counter(attr(href url), page)`. The extension does not estimate page numbers from manuscript line counts. In nonpaged HTML, the CSS provides an occurrence-label fallback where supported; these fallback numbers are not printed page numbers.

The stylesheet is neutral, with two columns and no fixed typeface or theme. Consumers can override typography, pagination, and layout. Do not combine two HTML5 converter extensions that both override index-term conversion without an explicit integration test.

## Verify the rendered numbers

When converting HTML, explicitly request a sidecar describing the generated index entries and their exact destination IDs:

```bash
BOOKTOOL_PRINT_INDEX_TARGETS=build/index-targets.json \
  asciidoctor -r /path/to/print_index.rb -b html5 book.adoc
```

Use a new sidecar path in an existing directory. The converter refuses to overwrite an existing file; the caller must manage generated artifacts. The sidecar records the heading and ordered destination list for each emitted term, not page numbers. It contains manuscript-derived terms; do not publish private sidecars.

Use the same HTML for the PDF render. Copy the sidecar entries into the `print_index.entries` array of the PDF expectation manifest, adding the physical index page and optional column index to each. Set the first numbered physical page and first decimal label to match the layout. Then run:

```bash
bibliomatics pdf-verify --input build/book.pdf \
  --manifest metadata/pdf-checks.json --report build/pdf-light.json
```

The checker derives each expected printed number from the actual named PDF destination and compares it with the extracted row. It does not estimate page numbers from source lines or accept fallback occurrence numbers. The PDF renderer must preserve named destinations. Exact names and single extracted lines remain defaults; the verifier supports opt-in source-anchor resolution and explicit labelled/wrapped syntax for compatible renderers and layouts. See [PDF verification](pdf-verification.md) for exact contracts and limits.

Tests verify visible and invisible markers, anchors, per-section deduplication, alphabetical order, and independent document state using the real Asciidoctor parser. The converter sidecar and HTML anchors are tested together. The PDF preflight is tested with real synthetic PDFs; integration with a particular paged-media renderer and its page numbering remains a consumer gate. PDF/EPUB rendering, page-number semantics across front matter, and multi-volume index design remain consumer responsibilities.

## Section-local occurrence anchors

By default the extension numbers occurrence anchors in document order
(`tbk-index-occurrence-N`), so adding one term renames every later anchor.
Set the document attribute `tbk-index-anchors` to `section` (for example
`-a tbk-index-anchors=section`) to name each occurrence after its owning
section and its ordinal within that section: `tbk-ix-<section id>-<k>`, or
`tbk-ix-front-<k>` before the first section. An edit then renames anchors only
inside the edited section, which [incremental layout units](../architecture/incremental-units-design.md)
require. Section mode fails the conversion when a section containing a term
has no ID (keep `sectids` or give explicit IDs) or when an anchor name is
already taken. `sequence` is the default; any other value fails. Index
entries, target sidecars and printed page numbers are otherwise unchanged.

Section-mode anchors are bounded so that PDF destination names stay within
the 127-byte PDF name limit. A paged-media renderer names each destination
after the anchor: Vivliostyle uses `viv-id-` plus the document URL and the
anchor, writing every UTF-16 code unit other than an ASCII letter, digit,
`-` or `_` as `:xxxx`, five bytes (for
`http://localhost:14571/vivliostyle/book.html#` that prefix is 84 bytes,
leaving 43). The document attribute `tbk-index-anchor-max-bytes` is the
budget for the whole anchor, `tbk-ix-` and `-<k>` included, in that
encoding: default 40, from 24 to 4096; set it to 127 minus your renderer's
prefix. An anchor within the budget keeps its name (a character outside
that set counts five bytes). A longer one, for example under a long
generated section ID, becomes `tbk-ix-<prefix>-<hash>-<k>`, made of
letters, digits, `-` and `_` only, so its bytes are its encoded bytes: the
section ID with every other character replaced by `_`, cut to fit (four
ordinal digits are reserved, so every occurrence in the section shares
it), then the first eight hexadecimal digits of the SHA-256 of the full
section ID. The name depends only on the section ID and the ordinal, so
section-local edit stability is kept. Two sections whose shortened names
would coincide fail the conversion (give one a different explicit ID), as
does any anchor that would still exceed the budget. `units check` refuses
an edition with a link target whose destination name would exceed 127
bytes on the configured `render.port`.
