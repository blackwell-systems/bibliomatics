"""Page-number cross-references in body chapters (PL2 stress design).

``--xrefs pages`` is a fixture design applied to the control and every
candidate alike. Without it the generated fixture is unchanged.

* Each chapter's opening prints the page of its neighbours and of their
  calibration anchors: "See next (p. 93), previous (p. 71), calibration 9
  (p. 104) and calibration 7 (p. 83)." (no wrap-around at the ends). The
  renderer lays out such generated content as a pseudo-element span with a
  span for the number; assembled units mirror that structure in the HTML
  (``materialize``), because a literal number in generated content is shaped
  as one run and shifts the glyphs after it by a fraction of a pixel. Every
  body unit then prints page
  numbers of targets in other units, forward and backward, so a page shift
  or a moved target changes what a body unit prints.
* Each chapter's first station carries an inline anchor ``calib-<n>``.
* Two digit probes at the end of chapter ``probe`` print the page of
  ``unit-<target>`` in a box 2.5 digits wide that breaks inside the number.
  Each probe fills its page but one line: a two-digit page fits, while a
  three-digit page wraps to a second line and pushes the box to a new page.
  A digit-width transition of the target therefore adds two pages (keeping
  the parity of everything after it) to the unit that holds the probes.
"""
import re

XREFS = ("none", "pages")
CSS = """
/* PL2 stress design: page-number cross-references and digit probes */
.pageref a::after { content: " (p. " target-counter(attr(href url), page) ")"; }
.tbk-digit-probe { break-before: page; line-height: 6mm; }
.tbk-digit-fill { height: 170mm; }
.tbk-digit-box { display: inline-block; width: {width}ch; word-break: break-all; }
.tbk-digit-box a::after { content: target-counter(attr(href url), page); }
"""
PROBE = ('<div class="tbk-digit-probe"><div class="tbk-digit-fill"></div>'
         '<span class="tbk-digit-box"><a href="#unit-{target}"></a></span></div>')


def shape(chapters, per_part):
    """(probe chapter, target chapter): the target opens the third part."""
    target = 2 * per_part
    if target >= chapters:
        raise ValueError("the digit probe needs at least three parts")
    return target - 1, target


def manuscript(text, chapters, per_part):
    """The AsciiDoc source with page-number cross-references and probes."""
    probe, target = shape(chapters, per_part)
    for c in range(chapters):
        n, p = (c + 1) % chapters, (c - 1) % chapters
        old = f"See <<unit-{n},next>> and <<unit-{p},previous>>."
        # Neighbours only, without wrapping around the book, so that a reference never
        # points from the first chapters to the last.
        refs = ([f"[.pageref]#<<unit-{n},next>>#"] if c + 1 < chapters else []) + \
               ([f"[.pageref]#<<unit-{p},previous>>#"] if c > 0 else []) + \
               ([f"[.pageref]#<<calib-{n},calibration {n}>>#"] if c + 1 < chapters else []) + \
               ([f"[.pageref]#<<calib-{p},calibration {p}>>#"] if c > 0 else [])
        new = "See " + ", ".join(refs[:-1]) + " and " + refs[-1] + "."
        if text.count(old) != 1:
            raise ValueError(f"chapter {c} opening not found")
        text = text.replace(old, new)
        first = f"Station {c:02}-0000 records"
        if text.count(first) != 1:
            raise ValueError(f"chapter {c} first station not found")
        text = text.replace(first, f"[[calib-{c}]]{first}")
    lines = text.split("\n")
    nxt = lines.index(f"[#unit-{probe + 1}]")
    while lines[nxt - 1] == "" or lines[nxt - 1].startswith("= Sector"):
        nxt -= 1
    block = ["", "++++", PROBE.format(target=target), "++++", "", "++++", PROBE.format(target=target), "++++", ""]
    return "\n".join(lines[:nxt] + block + lines[nxt:])


def users(text):
    """Whether converted HTML prints page numbers of link targets in a body unit."""
    return 'class="pageref"' in text or 'class="tbk-digit-box"' in text


def probe_width(scale, chapters, per_part):
    """Box width in ch: the digits of the target's estimated page plus a half.

    The probe must hold the target's page number on one line in the base
    fixture and wrap when the number gains a digit. The target opens the
    third part, so its page is estimated as its share of the nominal scale;
    at least two digits (2.5ch, the width used at 100 and 500 pages).
    """
    _, target = shape(chapters, per_part)
    estimate = max(1, round(scale * target / chapters))
    return max(2, len(str(estimate))) + 0.5


def apply(path, design, chapters, per_part, scale=500):
    if design == "none":
        return
    if design not in XREFS:
        raise ValueError(f"unknown cross-reference design {design}")
    source, style = path / "book.adoc", path / "layout.css"
    source.write_text(manuscript(source.read_text(), chapters, per_part))
    style.write_text(style.read_text() + CSS.replace("{width}", str(probe_width(scale, chapters, per_part))))


def digit_widths(before, after):
    """Targets whose printed page changes its number of digits."""
    return sorted(a for a in before.keys() & after.keys()
                  if re.fullmatch(r"[0-9]+", str(before[a])) and re.fullmatch(r"[0-9]+", str(after[a]))
                  and len(str(before[a])) != len(str(after[a])))


PSEUDO = '<span class="tbk-ref-after"> (p. <span class="tbk-ref-page">{page}</span>)</span>'
UNIT_CSS = ("\n/* Units: page references are materialized as elements (xrefs.materialize) */\n"
            ".pageref a::after { content: none; }\n")


def materialize(link, page):
    """The HTML for one page-reference link with its printed page as elements."""
    if not link.endswith("</a>"):
        raise ValueError("page reference without a closing link")
    return link[:-len("</a>")] + PSEUDO.format(page=page) + "</a>"
