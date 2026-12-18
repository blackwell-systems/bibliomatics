"""Deterministic edits of the synthetic fixture for incremental layout (PL3).

Each edit is applied to the generated manuscript and stylesheet before
conversion, so the monolithic control and every candidate render the same
edited fixture. Edits are small, synthetic and seeded only by the fixture
shape: the edited chapter is always the middle chapter, so units exist both
before and after it. Every text replacement must match exactly once.

* ``length``: a length-preserving word change on the chapter's first station.
* ``grow``: two extra station pages after the chapter's first station (an even
  page count, so the chapter end keeps its parity and later pages shift by 2).
* ``parity``: one extra station page, which flips the recto/verso side of every
  later page in the chapter. The next chapter starts on a recto, so the blank
  before it appears or disappears; the measured shift is 0 or 2 pages.
* ``anchor``: moves the chapter's index occurrences (link targets printed by the
  index unit) from the chapter opening to its last station.
* ``index``: adds an index term to the chapter. The converter numbers
  occurrence anchors in document order, so every later occurrence anchor is
  renamed as well.
* ``style``: a shared stylesheet change, which invalidates every unit.
* ``tail``: one extra station page in the last chapter. Before an index that
  starts on a page break (the ``index-page`` unit design), this flips the
  side the index starts on.

Two PL2 stress cases need the ``--xrefs pages`` design (``xrefs.py``):

* ``xref-move``: moves the calibration anchors of the edited chapter and of
  the chapter before it (a forward and a backward cross-unit reference
  target, each printed with its page by the neighbouring chapters) from the
  first station to the chapter's last station, without adding pages.
* ``digits``: ten extra station pages early in the book (chapter 1), so
  that targets after it move from two-digit to three-digit pages where the
  book is long enough; the digit probes then wrap and grow their unit.
"""
import re

from fixture import index_terms

CASES = ("length", "grow", "parity", "anchor", "index", "style", "xref-move", "digits", "tail")
DIGITS_CHAPTER, DIGITS_PAGES = 1, 10
STYLE = "\n/* PL3 shared style edit */\nth { font-style: italic; }\n"


def chapter(chapters):
    """The edited chapter: the middle one."""
    return chapters // 2


def station(label):
    """A short extra station that fills exactly one page (it breaks before)."""
    return ["[.station]", "--", f"Station {label} records voltage samples in order.", "",
            "[source]", "----", "samples = read_channel()", "for value in samples:",
            "    record(value)", "----", "", '[cols="1,1",options="header"]', "|===",
            "|Sample |Reading", "|0 |7", "|===", "--", ""]


def replace_once(text, old, new):
    if text.count(old) != 1:
        raise ValueError(f"edit target occurs {text.count(old)} times: {old!r}")
    return text.replace(old, new, 1)


def after_first_station(lines, k):
    """Index just after the first station's table of chapter ``k``."""
    # The first station may open with an inline anchor (``--xrefs pages``).
    head = [i for i, line in enumerate(lines) if re.match(rf"(\[\[[^\]]+\]\])?Station {k:02}-0000 ", line)]
    if len(head) != 1:
        raise ValueError("first station not found")
    closes = [i for i in range(head[0], len(lines)) if lines[i] == "|==="]
    if len(closes) < 2:
        raise ValueError("first station table not found")
    return closes[1] + 2  # The closing |=== and the blank line after it.


def last_station_end(lines, k, chapters):
    """Index of the last line of chapter ``k`` (before the next chapter)."""
    nxt = [i for i, line in enumerate(lines) if line == f"[#unit-{k + 1}]"] if k + 1 < chapters else [len(lines)]
    if len(nxt) != 1:
        raise ValueError("next chapter not found")
    end = nxt[0]
    while end > 0 and (lines[end - 1] == "" or lines[end - 1].startswith("= Sector")):
        end -= 1
    return end


def manuscript(text, case, chapters, digit_pages=DIGITS_PAGES):
    """The edited AsciiDoc source."""
    k = chapter(chapters)
    if case == "length":
        # Same character count; one short line on a page with free space.
        return replace_once(text, f"Station {k:02}-0000 records voltage", f"Station {k:02}-0000 records current")
    if case in ("grow", "parity"):
        lines = text.split("\n")
        at = after_first_station(lines, k)
        extra = [line for n in range(2 if case == "grow" else 1) for line in station(f"{k:02}-E{n}")]
        return "\n".join(lines[:at] + extra + lines[at:])
    if case == "anchor":
        sentence = f"Record ((Sensor {k})) using ((Channel {k}))."
        text = replace_once(text, sentence + "\n", "")
        lines = text.split("\n")
        end = last_station_end(lines, k, chapters)
        # Inside the last station's open block when there is one.
        at = end - 1 if lines[end - 1] == "--" else end
        return "\n".join(lines[:at] + ["", sentence, ""] + lines[at:])
    if case == "index":
        return replace_once(text, f"Record ((Sensor {k})) using", f"Record ((Sensor {k})) and ((Gauge {k})) using")
    if case == "style":
        return text
    if case == "xref-move":
        for c in (k, k - 1):
            anchor = f"[[calib-{c}]]"
            text = replace_once(text, anchor + f"Station {c:02}-0000 records", f"Station {c:02}-0000 records")
            lines = text.split("\n")
            end = last_station_end(lines, c, chapters)
            at = end - 1 if lines[end - 1] == "--" else end
            text = "\n".join(lines[:at] + ["", f"{anchor}Calibration checked.", ""] + lines[at:])
        return text
    if case == "tail":
        lines = text.split("\n")
        at = after_first_station(lines, chapters - 1)
        extra = station(f"{chapters - 1:02}-T0")
        return "\n".join(lines[:at] + extra + lines[at:])
    if case == "digits":
        lines = text.split("\n")
        at = after_first_station(lines, DIGITS_CHAPTER)
        extra = [line for n in range(digit_pages) for line in station(f"{DIGITS_CHAPTER:02}-D{n}")]
        return "\n".join(lines[:at] + extra + lines[at:])
    raise ValueError(f"unknown edit {case}")


def stylesheet(css, case):
    return css + STYLE if case == "style" else css


def terms(chapters, case=None):
    """Index terms of the (edited) fixture in the extension's order."""
    out = index_terms(chapters)
    if case == "index":
        out = sorted(out + [f"Gauge {chapter(chapters)}"], key=str.lower)
    return out


def apply(path, case, chapters, digit_pages=DIGITS_PAGES):
    """Edit the generated fixture in ``path`` in place; None leaves it unchanged."""
    if case is None:
        return
    if case not in CASES:
        raise ValueError(f"unknown edit {case}")
    source, style = path / "book.adoc", path / "layout.css"
    source.write_text(manuscript(source.read_text(), case, chapters, digit_pages))
    style.write_text(stylesheet(style.read_text(), case))
