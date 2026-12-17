"""Opt-in fixture designs: page-number reset and paged footnotes (PL0 controls).

Both designs apply identically to the monolithic control and every candidate
layout. The default fixture adds nothing, so its sources stay byte-identical.

Page labels (``front-roman``): the front matter (title and contents) is a
named page ``front`` printing its own lower-roman counter, the blank before
the body carries no folio, and the body starts at 1 without any reset: front
pages do not increment the page counter. Pinned Core 2.45.1 support:

* named pages select ``@page front`` and ``@page front:blank`` (css-page.ts
  lines 3213-3219 and 3267-3269); ``lower-roman`` is built in (assets.ts
  lines 1781-1785);
* an explicit ``counter-increment: page 0`` suppresses the implicit page
  increment (counters.ts lines 1150-1158) and a custom page counter is
  defined at 0 and incremented in the same page context (lines 1234-1244),
  so front pages keep the page counter at 0, number themselves i, ii, ...,
  and the first body page prints 1 by the ordinary increment;
* the content wrapper and the endnote container share one named page
  ``body``, so the only page-type change is front to body. Each element
  whose page type changes is given a page break and moves the previous and
  current page types (vgen.ts lines 1684-1711); the blank after the front
  matter then takes the previous type ``front`` (ops.ts lines 1009-1021 and
  3123-3134). Run 50070104613 used exactly this naming: 29 pages, the part
  heading on page 3 and an unnumbered blank on page 2, as in the default.

Rejected, with evidence:

* an element ``counter-reset: page`` opens a nested document scope of the
  counter (css-cascade.ts lines 3937-3951); a margin-box ``counter(page)``
  adjusts only the outermost scope and prints the innermost (lines
  2954-2965), so every page inside the element printed the reset value
  (run 50070104613: every body page printed 1 until the wrapper ended);
* a named page ``body-start`` on the part heading with a page-context reset
  left the wrapper between ``front`` and ``body-start`` unnamed. That
  extra page-type change put a plain page break on the wrapper, the
  heading lost its recto blank, and the reset type persisted over several
  pages (run 50071770244: 27 pages, heading on page 2, folio 2 on pages 2
  to 4). Page-context resets are local overrides for margin boxes
  (css-cascade.ts lines 2899-2903, counters.ts lines 1171-1181).

Spine layouts are refused with this design: the next spine item's counter
starts at the previous item's last page counter plus one (epub.ts lines
4131-4142), which assumes every page increments, and the blank the renderer
inserts at an item start belongs to that item and increments it.

Neither the CLI nor Core writes ``/PageLabels`` (no occurrence in CLI 11.3.3
or Core 2.45.1 sources), so printed labels exist only as page text and PDF
viewers keep physical page numbers.

Paged footnotes (``paged``): each converter endnote becomes an inline
``float: footnote`` element directly after its reference, keeping the
converter's static number in the reference and the note. Core's own call and
marker use ``counter(footnote)`` (assets.ts lines 1358-1366), which is reset
on every document root and incremented by each footnote float (css-cascade.ts
lines 4029-4062) and so would restart
in every spine item or unit; this design suppresses both and keeps the
static numbers, so spine items and units number footnotes like the control.
"""
import html as markup
import json
import re
import subprocess

PAGE_LABELS = ("decimal", "front-roman")
FOOTNOTES = ("endnotes", "paged")
# The first part heading: the body restarts its numbering here.
BODY_ANCHOR = "_sector_1"
LABEL_CSS = """
/* Opt-in page labels: roman front matter, body counted from 1. */
#header { page: front; }
#content, #footnotes, #footer { page: body; }
@page front {
  counter-increment: page 0 tbk-front-page 1;
  @bottom-center { content: counter(tbk-front-page, lower-roman); }
}
@page front:blank { @bottom-center { content: none; } }
"""
RULE = re.compile(r"([^{}]+)\{([^{}]*)\}")


def element_page_resets(css):
    """Selectors outside @page that reset, set or increment the page counter."""
    flat = re.sub(r"@page[^{]*\{(?:[^{}]|\{[^{}]*\})*\}", "", re.sub(r"/\*.*?\*/", "", css, flags=re.S))
    return [sel.strip() for sel, body in RULE.findall(flat)
            if re.search(r"counter-(?:reset|set|increment)\s*:[^;]*\bpage\b", body)]
FOOTNOTE_CSS = """
/* Opt-in paged footnotes: static converter numbers, no generated call or marker. */
.tbk-paged-footnote { float: footnote; font-size: 0.85em; }
.tbk-paged-footnote::footnote-call { content: none; }
.tbk-paged-footnote::footnote-marker { content: none; }
"""
DEFINITION = re.compile(r'<div class="footnote" id="(_footnotedef_(\d+))">\n(.*?)\n</div>\n', re.S)
REFERENCE = '<a id="_footnoteref_{n}" class="footnote" href="#_footnotedef_{n}"'


def css(page_labels="decimal", footnotes="endnotes"):
    """The stylesheet addition for the chosen designs; empty by default."""
    if page_labels not in PAGE_LABELS or footnotes not in FOOTNOTES:
        raise ValueError("unsupported fixture design")
    return (LABEL_CSS if page_labels == "front-roman" else "") + (FOOTNOTE_CSS if footnotes == "paged" else "")


def roman(n):
    if not 1 <= n <= 3999:
        raise ValueError("roman numerals cover 1 to 3999")
    out = ""
    for value, symbol in ((1000, "m"), (900, "cm"), (500, "d"), (400, "cd"), (100, "c"), (90, "xc"),
                          (50, "l"), (40, "xl"), (10, "x"), (9, "ix"), (5, "v"), (4, "iv"), (1, "i")):
        while n >= value:
            out, n = out + symbol, n - value
    return out


class Labels:
    """Printed page labels from physical pages.

    ``body`` is the physical page of the body's first page (label 1), or None
    when numbering is continuous. Front pages are lower-roman.
    """

    def __init__(self, body=None):
        if body is not None and (body < 1 or body % 2 == 0):
            raise ValueError("the body starts on an odd physical page")
        self.body = body

    def number(self, page):
        """The page counter value printed on a physical page."""
        if self.body is None:
            return page
        return page if page < self.body else page - self.body + 1

    def label(self, page):
        if self.body is not None and page < self.body:
            return roman(page)
        return str(self.number(page))

    def numbered(self, page):
        """Whether a blank on this physical page carries a folio by design."""
        return self.body is None or page > self.body


def paged_footnotes(html):
    """Move each endnote to directly after its reference as a footnote float.

    Returns the new HTML and {number: note text}. Every definition must have
    exactly one reference and the endnote container keeps only what else it
    holds (the print index).
    """
    notes = {}

    def lift(match):
        notes[int(match.group(2))] = match.group(3)
        return ""
    out = DEFINITION.sub(lift, html)
    if not notes:
        raise ValueError("no converter footnotes to page")
    out = out.replace('<div id="footnotes">\n<hr>\n', '<div id="footnotes">\n', 1)
    texts = {}
    for n, body in sorted(notes.items()):
        ref = REFERENCE.format(n=n)
        if out.count(ref) != 1:
            raise ValueError(f"footnote {n} has {out.count(ref)} references")
        at = out.index("</sup>", out.index(ref)) + len("</sup>")
        note = f'<span class="tbk-paged-footnote" id="_footnotedef_{n}">{body}</span>'
        out = out[:at] + note + out[at:]
        texts[n] = " ".join(markup.unescape(re.sub(r"<[^>]+>", "", body)).split())
    if 'class="footnote" id="_footnotedef_' in out:
        raise ValueError("unrecognized converter footnote definition")
    return out, texts


def footnote_placement(anchors, pages, texts):
    """Require each note on its reference's page, with its text on that page.

    ``anchors`` maps logical anchors to physical pages and ``pages`` holds the
    extracted text of each page. Returns {number: page}.
    """
    placed = {}
    for n, text in sorted(texts.items()):
        ref, note = anchors.get(f"_footnoteref_{n}"), anchors.get(f"_footnotedef_{n}")
        if ref is None or note is None:
            raise ValueError(f"footnote {n} has no reference or note destination")
        if ref != note:
            raise ValueError(f"footnote {n}: reference on page {ref}, note on page {note}")
        words = pages[ref - 1].split()
        want = text.split()
        if not any(words[i:i + len(want)] == want for i in range(len(words))):
            raise ValueError(f"footnote {n} text is not on page {ref}")
        placed[n] = ref
    return placed


def check_folios(pages, labels):
    """Require the last line of every page with text to end in its label."""
    for i, page in enumerate(pages, 1):
        lines = [line.split() for line in page.splitlines() if line.strip()]
        if lines and lines[-1][-1] != labels.label(i):
            raise ValueError(f"page {i} prints {lines[-1][-1]}, expected {labels.label(i)}")


TOC_LINK = re.compile(r'<a href="#([^"]+)">(.*?)</a>')


def contents(html):
    """[(entry text, anchor)] of the converter's contents, in order."""
    start, end = html.find('<div id="toc"'), html.find('<div id="content">')
    if start < 0 or end < start:
        raise ValueError("no contents in the converted HTML")
    entries = [(" ".join(markup.unescape(re.sub(r"<[^>]+>", "", text)).split()), anchor)
               for anchor, text in TOC_LINK.findall(html[start:end])]
    if not entries:
        raise ValueError("empty contents")
    return entries


def check_contents(pages, entries, anchors, labels):
    """Require each contents entry to print its target's label, once.

    Only pages before the first target are searched, so headings and running
    heads in the body cannot match. Returns {anchor: printed label}.
    """
    first = min(anchors[a] for _, a in entries)
    printed = {}
    for text, anchor in entries:
        pattern = re.compile(rf"^\s*{re.escape(text)}\s+(\S+)\s*$")
        found = [m.group(1) for page in pages[:first - 1] for line in page.splitlines()
                 if (m := pattern.match(line))]
        want = str(labels.number(anchors[anchor]))
        if found != [want]:
            raise ValueError(f"contents entry {text!r} prints {found}, expected [{want!r}]")
        printed[anchor] = want
    return printed


def catalog_keys(pdf):
    """Keys of the PDF catalog, read with qpdf (records whether /PageLabels exists)."""
    def obj(ref):
        out = subprocess.check_output(["qpdf", "--json=2", "--json-key=qpdf", f"--json-object={ref}", str(pdf)])
        return next(iter(json.loads(out)["qpdf"][1].values()))["value"]
    return sorted(obj(obj("trailer")["/Root"]))
