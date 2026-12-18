import tempfile
import unittest
from pathlib import Path

from fixture import generate
import geometry
from geometry import Refused, color, contract, parse, projection, slots

HTML = '<html><head><link rel="stylesheet" href="layout.css"></head><body><img src="pulse.svg"></body></html>\n'


def theme_dir(root, theme, themed=False):
    path = root / theme
    path.mkdir()
    (root / "print_index.css").write_text(".tbk-print-index { break-before: page; }")
    generate(path, root, 16, theme)
    (path / "book.html").write_text(HTML)
    (path / "targets.json").write_text('{"entries": []}')
    if themed:
        geometry.themed(path, theme)
    return path


class Contract(unittest.TestCase):
    def test_colors(self):
        self.assertEqual(color("#fff"), "rgb(255, 255, 255)")
        self.assertEqual(color("#17212B"), "rgb(23, 33, 43)")
        self.assertEqual(color("rgb(1,2, 3)"), "rgb(1, 2, 3)")
        self.assertIsNone(color("currentColor"))
        self.assertIsNone(color("url(x.png)"))

    def test_parse_nested_and_strings(self):
        rules = parse('@page { size: A5; @bottom-center { content: "{;}"; } } a { color: #fff }')
        self.assertIn((("@page", "@bottom-center"), [("content", '"{;}"')]), rules)
        self.assertIn((("@page",), [("size", "A5")]), rules)
        self.assertIn((("a",), [("color", "#fff")]), rules)
        with self.assertRaises(ValueError):
            parse("a { color: red")

    def test_projection_keeps_layout(self):
        rules = parse("pre { background: #eee; padding: 2pt } a { color: #00f } b { background: url(x.png) }")
        self.assertEqual(projection(rules), [(("pre",), [("padding", "2pt")]),
                                             (("b",), [("background", "url(x.png)")])])
        self.assertEqual(slots(rules), {(("pre",), "background-color"): "#eee", (("a",), "color"): "#00f"})

    def test_light_dark_share_geometry(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            light, dark = theme_dir(root, "light"), theme_dir(root, "dark")
            t = contract(light, dark)
            palette = dict(t["palette"])
            self.assertEqual(palette["rgb(23, 33, 43)"], "rgb(238, 242, 245)")
            self.assertEqual(palette["rgb(255, 255, 255)"], "rgb(24, 33, 42)")
            self.assertEqual(palette["rgb(238, 242, 245)"], "rgb(36, 49, 60)")
            self.assertEqual({(s["property"], s["value"]) for s in t["pageSet"]},
                             {("background-color", "rgb(24, 33, 42)"), ("color", "rgb(238, 242, 245)")})
            # Both directions are derivable; dark to light removes the page paint.
            back = contract(dark, light)
            # The light page color is inherited from its root; the background is removed.
            self.assertEqual({(s["property"], s["value"]) for s in back["pageSet"]},
                             {("background-color", None), ("color", "rgb(23, 33, 43)")})
            self.assertIn("rgb(24, 33, 42)", back["residue"])
            # The dark page color is the light code background, so it is no residue.
            self.assertNotIn("rgb(238, 242, 245)", back["residue"])
            self.assertEqual(t["residue"], ["rgb(23, 33, 43)", "rgb(255, 255, 255)", "rgb(7, 92, 133)"])

    def test_wide_refused(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            with self.assertRaisesRegex(Refused, "layout-affecting"):
                contract(theme_dir(root, "light"), theme_dir(root, "wide"))

    def test_layout_and_content_changes_refused(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            light, dark = theme_dir(root, "light"), theme_dir(root, "dark")
            css = (dark / "layout.css").read_text()
            (dark / "layout.css").write_text(css + "\npre { border-width: 2px; }\n")
            with self.assertRaisesRegex(Refused, "layout-affecting"):
                contract(light, dark)
            (dark / "layout.css").write_text(css)
            (dark / "book.html").write_text(HTML.replace("<body>", "<body><p>x</p>"))
            with self.assertRaisesRegex(Refused, "HTML differs"):
                contract(light, dark)

    def test_ambiguous_palette_refused(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            light, dark = theme_dir(root, "light"), theme_dir(root, "dark")
            base = (light / "layout.css").read_text()
            (light / "layout.css").write_text(base + "\ncode { color: #075c85; }\n")
            (dark / "layout.css").write_text((dark / "layout.css").read_text() + "\ncode { color: #ffffff; }\n")
            with self.assertRaisesRegex(Refused, "maps to both"):
                contract(light, dark)
            # A palette color reused by paint that stays the same would be recolored.
            (light / "layout.css").write_text(base + "\nh3 { color: #075c85; }\n")
            (dark / "layout.css").write_text((dark / "layout.css").read_text().replace(
                "code { color: #ffffff; }", "h3 { color: #075c85; }"))
            with self.assertRaisesRegex(Refused, "unchanged slot"):
                contract(light, dark)

    def test_one_sided_and_unsupported_paint_refused(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            light, dark = theme_dir(root, "light"), theme_dir(root, "dark")
            css = (dark / "layout.css").read_text()
            (dark / "layout.css").write_text(css + "\nh3 { color: #abcdef; }\n")
            with self.assertRaisesRegex(Refused, "one theme only"):
                contract(light, dark)
            (dark / "layout.css").write_text(css + "\n@page :blank { background: #000; }\n")
            with self.assertRaisesRegex(Refused, "page-context"):
                contract(light, dark)

    def test_themed_images(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            light, dark = theme_dir(root, "light", True), theme_dir(root, "dark", True)
            with self.assertRaisesRegex(Refused, "HTML differs"):
                contract(light, dark)
            t = contract(light, dark, {"pulse-light.svg": "pulse-dark.svg"})
            self.assertEqual(t["images"], {"pulse-light.svg": "pulse-dark.svg"})
            svg = (dark / "pulse-dark.svg").read_text()
            (dark / "pulse-dark.svg").write_text(svg.replace('width="180"', 'width="190"'))
            with self.assertRaisesRegex(Refused, "declared size"):
                contract(light, dark, {"pulse-light.svg": "pulse-dark.svg"})


class Raster(unittest.TestCase):
    def test_ppm(self):
        with tempfile.TemporaryDirectory() as tmp:
            f = Path(tmp) / "p.ppm"
            f.write_bytes(b"P6\n2 1\n255\n" + bytes([1, 2, 3, 4, 5, 6]))
            self.assertEqual(geometry.ppm(f), (2, 1, bytes([1, 2, 3, 4, 5, 6])))

    def test_outline_count(self):
        self.assertEqual(geometry.outline_count([{"kids": [{"kids": []}, {}]}, {}]), 4)


if __name__ == "__main__":
    unittest.main()
