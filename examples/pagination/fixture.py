"""Synthetic field instrument handbook. No external files or network resources."""
from pathlib import Path

import designs

HERE = Path(__file__).resolve().parent
ACCEPTANCE = HERE.parent / "acceptance"
SCALES = (16, 100, 500, 1000, 2000)
THEMES = ("light", "dark", "wide")
# Instruments (chapters) and instruments per sector (part). The default shape is
# the hosted PL0 baseline; the larger one approximates a reference book with
# many shorter chapters grouped into parts.
SHAPES = {8: 2, 48: 4}


def manuscript(scale, chapters=8, boundary_notes=False):
    """The AsciiDoc source; ``boundary_notes`` adds a note to each chapter's last station.

    The added notes fall on the last page of each chapter, next to a spine or
    unit boundary, for the paged footnote design. The default is unchanged.
    """
    if scale not in SCALES:
        raise ValueError("unsupported nominal scale")
    if chapters not in SHAPES or scale <= chapters:
        raise ValueError("unsupported chapter count for this scale")
    per_part = SHAPES[chapters]
    lines = ["= Field instruments", ":doctype: book", ":reproducible:",
             ":sectnums:", ":toc:", ":toclevels: 1", ""]
    # Each station starts a new leaf. Keep chapter count and index size fixed.
    for chapter in range(chapters):
        if chapter % per_part == 0:
            lines.extend([f"= Sector {chapter // per_part + 1}", ""])
        lines.extend([f"[#unit-{chapter}]", f"== Instrument {chapter}", "",
                      f"Record ((Sensor {chapter})) using ((Channel {chapter})).",
                      f"See <<unit-{(chapter+1)%chapters},next>> and <<unit-{(chapter-1)%chapters},previous>>.",
                      "Check the origin.footnote:[Measure the first pulse twice.]", "",
                      "image::pulse.svg[Pulse,140]", "", "image::pulse.svg[Intrinsic]", ""])
        count = (scale - chapters + chapter) // chapters
        for i in range(count):
            if i:
                lines.extend(["[.station]", "--"])
            # Challenge the page breaker with one long unbreakable trace.
            trace = ([f"    record(samples[{j}])" for j in range(24)]
                     if chapter == 1 and i == 0 else ["    record(value)"])
            note = f"footnote:[Close the log of channel {chapter}.]" if boundary_notes and i == count - 1 else ""
            lines.extend([f"Station {chapter:02}-{i:04} records voltage samples in order.{note}", "",
                          "[source]", "----", "samples = read_channel()", "for value in samples:",
                          *trace, "----", "", '[cols="1,1",options="header"]',
                          "|===", "|Sample |Reading"])
            for row in range(35 if i == 0 and chapter == 0 else 4):
                lines.append(f"|{row} |{(17 * row + i + chapter) % 103}")
            lines.extend(["|===", ""])
            if i:
                lines.extend(["--", ""])
    return "\n".join(lines)


def index_terms(chapters=8):
    """Index terms in the extension's order (case-insensitive by term)."""
    return sorted((f"{x} {i}" for x in ["Channel", "Sensor"] for i in range(chapters)), key=str.lower)


BLANK_FOLIOS = ("numbered", "none")


def generate(path, assets, scale, theme, chapters=8, blank_folios="numbered",
             page_labels="decimal", footnotes="endnotes"):
    if theme not in THEMES:
        raise ValueError("unsupported theme")
    if blank_folios not in BLANK_FOLIOS:
        raise ValueError("unsupported blank page folio design")
    path.joinpath("book.adoc").write_text(manuscript(scale, chapters, footnotes == "paged"))
    path.joinpath("pulse.svg").write_text(
        '<svg xmlns="http://www.w3.org/2000/svg" width="180" height="40" viewBox="0 0 180 40">'
        '<path stroke="#658ad0" stroke-width="3" fill="none" d="M0 32H60V8H120V32H180"/></svg>')
    files = [ACCEPTANCE / "layout.css", assets / "print_index.css", ACCEPTANCE / "index-layout.css",
             ACCEPTANCE / ("dark.css" if theme == "dark" else "light.css"), HERE / "pagination.css"]
    css = "\n".join(f.read_text() for f in files)
    if theme == "wide":
        css += "\n@page { size: A4; }\n"
    if blank_folios == "none":
        # Edition design choice: intentionally blank pages carry no folio.
        css += "\n@page :blank { @bottom-center { content: none; } }\n"
    css += designs.css(page_labels, footnotes)  # Empty for the default fixture.
    path.joinpath("layout.css").write_text(css)
