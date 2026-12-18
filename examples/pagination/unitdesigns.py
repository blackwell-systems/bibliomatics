"""Opt-in fixture designs for the PL3 units contract (public, synthetic).

Each design changes the generated fixture the way real editions do and that
the units contract must reproduce exactly; ``config`` returns what a units
configuration declares for them. Applied to the control and the units build
alike, after the cross-reference design and before an edit.

* ``folios``: blank pages and named cover and opener pages print no folio
  (they still advance the page counter).
* ``first``: ``@page :first`` suppresses the running head on the edition's
  first page only.
* ``strings``: running strings set by several selectors: the running head is
  the chapter heading's text, emptied on part openers and set to a literal
  by the contents title; a second string, the part title, is printed on the
  left and carried into units that do not set it.
* ``counters``: book-wide chapter and part counters, reset on the body,
  incremented by chapter and part headings and printed before them.
* ``index-page``: the print index starts after a page break, not a recto
  break, so it starts on either side (the ``tail`` edit flips it).
* ``impact``: a rule whose match the materialized contents page numbers
  would change (the last child of a contents link); units render must
  refuse it.
* ``after-cascade``: a base and a more specific print-only override rule
  for the contents page number's ::after, differing in spacing and colour.
* ``excluded``: a book-wide chapter counter incremented by every section and
  printed before its heading, with two front sections before the first part
  (a preface and an introduction) that a ``:has()`` rule excludes with
  ``counter-increment: none``; every later chapter number depends on it.
* ``appendix``: appendices at the end of the first and the last part,
  counted by a separate book counter that a ``:has()`` rule with an
  attribute prefix selector increments instead of the chapter counter.
* ``appendix-inert``: the ``appendix`` rules without any appendix: the
  ``:has()`` rules match nothing and must change nothing.
* ``long-ids``: the converter's own section-local index anchors
  (``:tbk-index-anchors: section``) and a subsection whose long heading gets a
  long generated ID, holding an index occurrence: its anchor is shortened to
  the converter's byte budget, so every PDF destination name stays within
  127 bytes.
* ``index-link``: the contents gain an entry for the isolated print index's
  own heading (``#tbk-print-index``), whose page the front unit prints, and
  the index starts after a page break: the front unit's page references
  need a page from the last unit.
* ``lookup-index``: a lookup list in a middle part whose links (to chapters
  in other parts and to its own chapter) print their target's page through
  a declared page reference form other than a span class
  (``.lookup-index .ulist li a::after``), and a cross reference of a second
  form (``a.ixref::after``): every such unit takes part in reconciliation.
* ``href-rule``: the contents number their entries with a counter, and rules
  keyed on link href values (``li:has(> a[href="#unit-3"])`` and an
  ``[href^=...]`` rule inside ``#toc:has(...)``) skip or restyle entries that
  link into other units: they must match as in the edition after units
  rewrite cross-unit links.
* ``href-nested``: the same contents numbering, with the entries to skip
  chosen by ``:has(> a[href^=...])`` and ``[href$=...]`` selectors nested in
  ``:is()`` and ``:not()``.
* ``heading-view``: links inside headings are styled larger than the
  heading text; contents entries link to headings in later units, whose
  destinations (and the outline's) must keep the control's exact view.
* ``anchor-break``: a long paragraph of short sentences in a middle part,
  each followed by an empty index anchor, so that some anchor falls exactly
  where a line, and a page, breaks; every occurrence's page in the print
  index must equal the control's.
* ``trim``: a different page size and margins (170 mm by 240 mm, unequal
  margins), so that every destination's exact position is checked under a
  second page geometry.
* ``trim-inch`` and ``trim-tall``: two more page geometries (6 in by 9 in,
  a whole number of CSS px, and 189 mm by 246 mm), with other margins.
* ``trim-trade``: 7.5 in by 9.25 in, with other margins.
"""

import edits

DESIGNS = ("folios", "first", "strings", "counters", "index-page", "impact", "after-cascade", "excluded", "appendix",
           "appendix-inert", "long-ids", "index-link", "lookup-index", "href-rule", "href-nested",
           "heading-view", "anchor-break", "trim", "trim-inch", "trim-tall", "trim-trade")

FOLIOS_CSS = """
/* PL3 design: no folio on blank pages and on named cover and opener pages */
@page :blank { @bottom-center { content: none; } }
#header { page: cover; }
#content > h1.sect0 { page: opener; }
@page cover { @top-center { content: none; } @bottom-center { content: none; } }
@page opener { @bottom-center { content: none; } }
"""

FIRST_CSS = """
/* PL3 design: no running head on the edition's first page */
@page :first { @top-center { content: none; } }
"""

STRINGS_OLD = "h2 { string-set: instrument content(text); }\n"
STRINGS_CSS = """
/* PL3 design: running strings with several setters */
h2 { string-set: none; }
.sect1 > h2 { string-set: instrument content(text); }
#content > h1.sect0 { string-set: instrument "", section content(text); }
#toctitle { string-set: instrument "Contents"; }
@page { @top-left { content: string(section); font: 9pt sans-serif; } }
"""

COUNTERS_CSS = """
/* PL3 design: book-wide chapter and part counters */
body { counter-reset: chapter part; }
.sect1 > h2 { counter-increment: chapter; }
.sect1 > h2::before { content: counter(chapter) ". "; }
#content > h1.sect0 { counter-increment: part; }
#content > h1.sect0::before { content: "Part " counter(part) ": "; }
"""

INDEX_PAGE_CSS = """
/* PL3 design: the print index starts on the next page, either side */
div.sect1.tbk-print-index { break-before: page; }
"""

IMPACT_CSS = """
/* PL3 design: a rule that would match materialized page reference markup */
#toc li a > :last-child { font-style: italic; }
"""

AFTER_CASCADE_CSS = """
/* PL3 design: several rules style the contents page number's ::after */
#toc a::after { letter-spacing: 0.05em; }
@media print { #toc li a::after { letter-spacing: 0.2em; color: #8a3b12; } }
"""

EXCLUDED_SOURCE = """[preface#preface]
== About these instruments

Read the calibration notes first.

[#introduction]
== Introduction

The sectors follow.

"""

EXCLUDED_CSS = """
/* PL3 design: front sections excluded from the chapter count by :has() */
body { counter-reset: chapter; }
.sect1 { counter-increment: chapter; }
.sect1:has(> h2#preface), .sect1:has(> h2[id="introduction"]) { counter-increment: none; }
.sect1 > h2::before { content: counter(chapter) ". "; }
"""


def appendix_source(letter):
    return f"""[appendix#appx-{letter}]
== Calibration table {letter.upper()}

Reference values for sector calibration.

"""


APPENDIX_CSS = """
/* PL3 design: appendices counted by a :has() rule with an attribute prefix */
body { counter-reset: chapter appendix; }
.sect1 { counter-increment: chapter; }
.sect1:has(> h2[id^="appx-"]) { counter-increment: appendix; }
.sect1 > h2::before { content: counter(chapter) ". "; }
.sect1:has(> h2[id^="appx-"]) > h2::before { content: "Appendix " counter(appendix, upper-alpha) ". "; }
"""


LONG_SECTION = """=== Calibration of the long range pressure sensor array in the northern sector during winter maintenance

Check ((Sensor 1)) after maintenance.

"""


LOOKUP_CSS = """
/* PL3 design: page references of declared forms in a middle part */
.lookup-index .ulist li a::after { content: " p. " target-counter(attr(href url), page); }
a.ixref::after { content: " (page " target-counter(attr(href url), page) ")"; }
"""

HREF_RULE_CSS = """
/* PL3 design: contents rules keyed on href values into other units */
#toc li { counter-increment: tocentry; }
#toc li > a::before { content: counter(tocentry) " "; }
#toc li:has(> a[href="#unit-3"]) { counter-increment: none; }
#toc:has(a[href="#unit-5"]) li:has(> a[href^="#_sector_"]) > a { color: #8a3b12; }
"""

HREF_NESTED_CSS = """
/* PL3 design: contents rules with href selectors nested in :is() and :not() */
#toc li { counter-increment: tocentry; }
#toc li > a::before { content: counter(tocentry) " "; }
#toc :is(li:has(> a[href^="#unit-6"]), li:not(:has(> a[href*="sector"])):has(> a[href$="-2" s])) { counter-increment: none; }
"""

HEADING_VIEW_CSS = """
/* PL3 design: links in headings are set larger than the heading text */
h1 a, h2 a { font-size: 160%; line-height: 1.6; }
"""

TRIM_CSS = """
/* PL3 design: a second page geometry */
@page { size: 170mm 240mm; margin: 21mm 17mm 24mm; }
"""

TRIM_INCH_CSS = """
/* PL3 design: a page geometry in whole CSS px */
@page { size: 6in 9in; margin: 0.75in 0.6in 0.9in 0.8in; }
"""

TRIM_TALL_CSS = """
/* PL3 design: a third page geometry */
@page { size: 189mm 246mm; margin: 12mm 25mm; }
"""

TRIM_TRADE_CSS = """
/* PL3 design: a 7.5 in by 9.25 in page */
@page { size: 7.5in 9.25in; margin: 0.7in 0.65in 0.85in 0.8in; }
"""

ANCHOR_BREAK_SENTENCES = 400


def anchor_break_source():
    """Short sentences, each followed by an empty (concealed) index anchor."""
    return " ".join(f"Pulse noted.(((Mark {n:03})))" for n in range(1, ANCHOR_BREAK_SENTENCES + 1)) + "\n"


def terms(names):
    """Index terms the designs add to the fixture."""
    if "anchor-break" in names:
        return [f"Mark {n:03}" for n in range(1, ANCHOR_BREAK_SENTENCES + 1)]
    return []


def lookup_source(chapters, k):
    """A lookup list for chapter ``k``: chapters in other parts and its own."""
    targets = [0, chapters - 1, k]
    items = "\n".join(f"* <<unit-{t},Instrument {t}>>" for t in targets)
    return f"""Lookup: xref:unit-1[calibration,role=ixref].

[.lookup-index]
--
{items}
--
"""


def parse(text):
    """The designs named in a comma-separated list, validated."""
    names = [n for n in (text or "").split(",") if n]
    for n in names:
        if n not in DESIGNS:
            raise ValueError(f"unknown units design {n}")
    return names


def apply(path, names):
    """Edit the generated fixture in ``path`` in place."""
    style, source = path / "layout.css", path / "book.adoc"
    css = style.read_text()
    text = source.read_text()
    if "excluded" in names:
        first = text.index("\n= Sector 1\n") + 1
        text = text[:first] + EXCLUDED_SOURCE + text[first:]
        css += EXCLUDED_CSS
    if "appendix" in names:
        second = text.index("\n= Sector 2\n") + 1
        text = text[:second] + appendix_source("a") + text[second:]
        text = text.rstrip("\n") + "\n\n" + appendix_source("b")
    if "appendix" in names or "appendix-inert" in names:
        css += APPENDIX_CSS
    if "index-link" in names:
        css += INDEX_PAGE_CSS
    if "lookup-index" in names:
        lines = text.split("\n")
        chapters = sum(1 for line in lines if line.startswith("[#unit-"))
        k = edits.chapter(chapters)
        at = edits.last_station_end(lines, k, chapters)
        text = "\n".join(lines[:at] + ["", lookup_source(chapters, k).rstrip("\n"), ""] + lines[at:])
        css += LOOKUP_CSS
    if "href-rule" in names:
        css += HREF_RULE_CSS
    if "href-nested" in names:
        css += HREF_NESTED_CSS
    if "heading-view" in names:
        css += HEADING_VIEW_CSS
    if "anchor-break" in names:
        lines = text.split("\n")
        chapters = sum(1 for line in lines if line.startswith("[#unit-"))
        k = edits.chapter(chapters)
        at = edits.last_station_end(lines, k, chapters)
        text = "\n".join(lines[:at] + ["", anchor_break_source().rstrip("\n"), ""] + lines[at:])
    if "long-ids" in names:
        text = text.replace(":toclevels: 1\n", ":toclevels: 1\n:tbk-index-anchors: section\n", 1)
        lines = text.split("\n")
        at = edits.last_station_end(lines, 1, sum(1 for line in lines if line.startswith("[#unit-")))
        text = "\n".join(lines[:at] + ["", LONG_SECTION.rstrip("\n"), ""] + lines[at:])
    source.write_text(text)
    if "folios" in names:
        css += FOLIOS_CSS
    if "first" in names:
        css += FIRST_CSS
    if "strings" in names:
        if css.count(STRINGS_OLD) != 1:
            raise ValueError("the fixture's running string rule changed")
        css = css.replace(STRINGS_OLD, "") + STRINGS_CSS
    if "counters" in names:
        css += COUNTERS_CSS
    if "index-page" in names:
        css += INDEX_PAGE_CSS
    if "impact" in names:
        css += IMPACT_CSS
    if "after-cascade" in names:
        css += AFTER_CASCADE_CSS
    if "trim" in names:
        css += TRIM_CSS
    if "trim-inch" in names:
        css += TRIM_INCH_CSS
    if "trim-tall" in names:
        css += TRIM_TALL_CSS
    if "trim-trade" in names:
        css += TRIM_TRADE_CSS
    style.write_text(css)


def config(names):
    """Units configuration entries the designs need."""
    out = {}
    if "strings" in names:
        out["running_strings"] = [
            dict(name="instrument", setters=[".sect1 > h2", "#content > h1.sect0", "#toctitle"]),
            dict(name="section", setters=["#content > h1.sect0"])]
    if "counters" in names:
        out["book_counters"] = ["chapter", "part"]
    if "excluded" in names:
        out["book_counters"] = ["chapter"]
    if "appendix" in names or "appendix-inert" in names:
        out["book_counters"] = ["chapter", "appendix"]
    if "lookup-index" in names:
        out["page_references"] = [".lookup-index .ulist li a::after", "a.ixref::after"]
    if "href-rule" in names or "href-nested" in names:
        out["local_counters"] = ["station", "tocentry"]
    return out


def converted(path, names):
    """Edit the converted ``book.html`` in ``path`` in place (after conversion)."""
    if "index-link" in names:
        html = (path / "book.html").read_text()
        toc = html.index('<div id="toc"')
        end = html.index("</ul>\n</div>", toc)  # The top-level contents list.
        entry = '<li><a href="#tbk-print-index">Index</a></li>\n'
        (path / "book.html").write_text(html[:end] + entry + html[end:])
