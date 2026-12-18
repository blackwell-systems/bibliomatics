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
"""

DESIGNS = ("folios", "first", "strings", "counters", "index-page", "impact", "after-cascade")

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


def parse(text):
    """The designs named in a comma-separated list, validated."""
    names = [n for n in (text or "").split(",") if n]
    for n in names:
        if n not in DESIGNS:
            raise ValueError(f"unknown units design {n}")
    return names


def apply(path, names):
    """Edit the generated fixture in ``path`` in place."""
    style = path / "layout.css"
    css = style.read_text()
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
    return out
