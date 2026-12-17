"""Opt-in fixture designs: page-number reset and paged footnotes (PL0 controls).

Both designs apply identically to the monolithic control and every candidate
layout. The default fixture adds nothing, so its sources stay byte-identical.

Page labels (``front-roman``): the front matter (title and contents) is a
named page ``front`` with a lower-roman folio, the blank before the body
carries no folio, and the body restarts at 1 on the first part heading, a
named page ``body-start`` whose page context resets the page counter.
Pinned Core 2.45.1 support:

* named pages through the ``page`` property select ``@page front`` and
  ``@page body-start``, also combined with ``:blank`` (css-page.ts lines
  3213-3219 and 3267-3269); ``lower-roman`` is built in (assets.ts lines
  1781-1785);
* a page starting at a wrapper takes the named page of its first in-flow
  child (ops.ts lines 1009-1040), so the first body page is ``body-start``
  whether it starts at the content wrapper or at the heading, in the control
  and in a spine item or unit that begins with the body;
* a blank page whose next element has an explicit named page takes the
  previous page's type (ops.ts lines 1009-1021 and 3123-3134), so the blank
  after the front matter is a ``front`` (or, if it resolves to the next
  element, ``body-start``) blank; both are left without a folio;
* a page-context ``counter-reset: page 0`` defines the counter and the
  implicit increment still applies, so the page prints 1 and later pages
  continue from it (counters.ts lines 1150-1164, 1171-1181 and 1228-1232).
  Assembled units already rely on this form with ``@page :first``.

An element ``counter-reset: page`` is not used: it opens a nested document
scope of the counter (css-cascade.ts lines 3937-3951) and a margin-box
``counter(page)`` adjusts only the outermost scope and prints the innermost
(lines 2954-2965), so every page that starts inside the element prints the
reset value until the scope ends (lines 4128-4140). A reset on the content
wrapper made every body page print 1.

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
/* Opt-in page labels: roman front matter, body restarting at 1. */
#header { page: front; }
#_sector_1 { page: body-start; }
@page front { @bottom-center { content: counter(page, lower-roman); } }
@page front:blank { @bottom-center { content: none; } }
@page body-start { counter-reset: page 0; }
@page body-start:blank { @bottom-center { content: none; } }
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
