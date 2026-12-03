# Paged-media index

The inline print index complements the metadata glossary, subject, package and API indexes. It follows the established Asciidoctor and CSS paged-media method: mark terms in prose, insert unique anchors at the marked positions, group the first occurrence of each case-insensitive term in each section, sort the terms, and append linked index entries.

Use visible `((term))` and hidden `(((term)))` AsciiDoc markers in body prose. As in the original technique, multi-level index terms are currently grouped by their first term. Use explicit metadata indexes for separate API names, glossary definitions, or subject relationships.

Load the HTML5 converter extension:

    asciidoctor -r /path/to/print_index.rb -b html5 book.adoc

Include technical_book_toolkit/assets/print_index.css after the consumer's layout stylesheet. Vivliostyle computes printed page numbers from the anchor targets using `target-counter(attr(href url), page)`. The extension does not estimate page numbers from manuscript line counts. In nonpaged HTML, the CSS provides an occurrence-label fallback where supported; these fallback numbers are not printed page numbers.

The stylesheet is neutral, with two columns and no fixed typeface or theme. Consumers can override typography, pagination, and layout. The earlier books' own converter and stylesheet remain untouched. Do not combine two HTML5 converter extensions that both override index-term conversion without an explicit integration test.

Tests verify visible and invisible markers, anchors, per-section deduplication, alphabetical order, and independent document state using the real Asciidoctor parser. A consumer must additionally verify actual PDF page references in its pinned renderer. PDF/EPUB rendering, page-number semantics across front matter, and multi-volume index design remain consumer responsibilities.
