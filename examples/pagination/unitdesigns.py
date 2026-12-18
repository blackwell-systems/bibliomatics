"""Opt-in fixture designs for the PL3 units contract (public, synthetic).

Each design changes the generated fixture the way real editions do and that
the units contract must reproduce exactly; ``config`` returns what a units
configuration declares for them. Applied to the control and the units build
alike, after the cross-reference design and before an edit.

* ``folios``: blank pages and named cover and opener pages print no folio
  (they still advance the page counter).
* ``first``: ``@page :first`` suppresses the running head on the edition's
  first page only.
"""

DESIGNS = ("folios", "first")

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
    style.write_text(css)


def config(names):
    """Units configuration entries the designs need."""
    return {}
