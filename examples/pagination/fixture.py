"""Synthetic field instrument handbook. No external files or network resources."""
from pathlib import Path

HERE = Path(__file__).resolve().parent
ACCEPTANCE = HERE.parent / "acceptance"
SCALES = (16, 100, 500, 1000, 2000)
THEMES = ("light", "dark", "wide")


def manuscript(scale):
    if scale not in SCALES:
        raise ValueError("unsupported nominal scale")
    lines = ["= Field instruments", ":doctype: book", ":reproducible:",
             ":sectnums:", ":toc:", ":toclevels: 1", ""]
    # Each station starts a new leaf. Keep chapter count and index size fixed.
    for chapter in range(8):
        if chapter % 2 == 0:
            lines.extend([f"= Sector {chapter // 2 + 1}", ""])
        lines.extend([f"[#unit-{chapter}]", f"== Instrument {chapter}", "",
                      f"Record ((Sensor {chapter})) using ((Channel {chapter})).",
                      f"See <<unit-{(chapter+1)%8},next>> and <<unit-{(chapter-1)%8},previous>>.",
                      "Check the origin.footnote:[Measure the first pulse twice.]", "",
                      "image::pulse.svg[Pulse,140]", "", "image::pulse.svg[Intrinsic]", ""])
        count = (scale - 8 + chapter) // 8
        for i in range(count):
            if i:
                lines.extend(["[.station]", "--"])
            # Challenge the page breaker with one long unbreakable trace.
            trace = ([f"    record(samples[{j}])" for j in range(24)]
                     if chapter == 1 and i == 0 else ["    record(value)"])
            lines.extend([f"Station {chapter:02}-{i:04} records voltage samples in order.", "",
                          "[source]", "----", "samples = read_channel()", "for value in samples:",
                          *trace, "----", "", '[cols="1,1",options="header"]',
                          "|===", "|Sample |Reading"])
            for row in range(35 if i == 0 and chapter == 0 else 4):
                lines.append(f"|{row} |{(17 * row + i + chapter) % 103}")
            lines.extend(["|===", ""])
            if i:
                lines.extend(["--", ""])
    return "\n".join(lines)


def generate(path, assets, scale, theme):
    if theme not in THEMES:
        raise ValueError("unsupported theme")
    path.joinpath("book.adoc").write_text(manuscript(scale))
    path.joinpath("pulse.svg").write_text(
        '<svg xmlns="http://www.w3.org/2000/svg" width="180" height="40" viewBox="0 0 180 40">'
        '<path stroke="#658ad0" stroke-width="3" fill="none" d="M0 32H60V8H120V32H180"/></svg>')
    files = [ACCEPTANCE / "layout.css", assets / "print_index.css", ACCEPTANCE / "index-layout.css",
             ACCEPTANCE / ("dark.css" if theme == "dark" else "light.css"), HERE / "pagination.css"]
    css = "\n".join(f.read_text() for f in files)
    if theme == "wide":
        css += "\n@page { size: A4; }\n"
    path.joinpath("layout.css").write_text(css)
