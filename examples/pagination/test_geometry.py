import tempfile
import unittest
from pathlib import Path

import appearance
from appearance import Refused, color, contract, image_map, parse, projection, slots, substitute
import geometry

HTML = '<html><head><link rel="stylesheet" href="layout.css"></head><body><img src="pulse.svg"></body></html>\n'


def theme_dir(root, theme, images="none", style="fixture"):
    path = root / f"{theme}-{style}-{images}"
    path.mkdir()
    (root / "print_index.css").write_text(".tbk-print-index { break-before: page; }")
    geometry.sources(path, root, 16, theme, 8, style)
    (path / "book.html").write_text(HTML)
    (path / "targets.json").write_text('{"entries": []}')
    if images != "none":
        geometry.themed(path, theme, images)
    return path


class Colors(unittest.TestCase):
    def test_colors(self):
        self.assertEqual(color("#fff"), "rgb(255, 255, 255)")
        self.assertEqual(color("#17212B"), "rgb(23, 33, 43)")
        self.assertEqual(color("rgb(1,2, 3)"), "rgb(1, 2, 3)")
        self.assertEqual(color("rgb(1 2 3 / 50%)"), "rgba(1, 2, 3, 0.5)")
        self.assertEqual(color("#00000080"), "rgba(0, 0, 0, 0.502)")
        self.assertEqual(color("hsl(0, 100%, 50%)"), "rgb(255, 0, 0)")
        self.assertEqual(color("transparent"), "rgba(0, 0, 0, 0)")
        self.assertEqual(color("Navy"), "rgb(0, 0, 128)")
        self.assertIsNone(color("currentColor"))
        self.assertIsNone(color("url(x.png)"))
        self.assertIsNone(color("rebeccapurple"))


class Stylesheets(unittest.TestCase):
    def test_parse_nested_and_strings(self):
        rules = parse('@page { size: A5; @bottom-center { content: "{;}"; } } a { color: #fff }')
        self.assertIn((("@page", "@bottom-center"), [("content", '"{;}"')]), rules)
        self.assertIn((("@page",), [("size", "A5")]), rules)
        self.assertIn((("a",), [("color", "#fff")]), rules)
        with self.assertRaises(ValueError):
            parse("a { color: red")

    def test_projection_keeps_layout(self):
        rules = parse("pre { background: #eee; padding: 2pt; border: 1px solid #ccc } a { color: #00f } "
                      "b { background: url(x.png) }")
        self.assertEqual(projection(rules), [(("pre",), [("padding", "2pt"), ("border", "1px solid")]),
                                             (("b",), [("background", "url(x.png)")])])
        s = slots(rules)
        self.assertEqual(s[(("pre",), "background-color")], "#eee")
        self.assertEqual(s[(("pre",), "border-left-color")], "#ccc")
        self.assertEqual(s[(("a",), "color")], "#00f")

    def test_custom_properties(self):
        rules = substitute(parse(":root { --x: #123456; --gap: 4pt } p { color: var(--x); margin: var(--gap) } "
                                 "q { color: var(--y, #fff) }"))
        self.assertEqual(slots(rules)[(("p",), "color")], "#123456")
        self.assertIn((("p",), [("margin", "4pt")]), projection(rules))
        # A color variable is paint; a length variable stays layout.
        self.assertIn(((":root",), [("--gap", "4pt")]), projection(rules))
        self.assertEqual(slots(rules)[(("q",), "color")], "#fff")
        with self.assertRaisesRegex(Refused, "outside the root"):
            substitute(parse(".box { --x: red } p { color: var(--x) }"))
        with self.assertRaisesRegex(Refused, "undefined"):
            substitute(parse("p { color: var(--missing) }"))


class Contract(unittest.TestCase):
    def test_light_dark_share_geometry(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            light, dark = theme_dir(root, "light"), theme_dir(root, "dark")
            t = contract(light, dark)
            palette = {color(a): color(b) for a, b in t["palette"]}
            self.assertEqual(palette["rgb(23, 33, 43)"], "rgb(238, 242, 245)")
            self.assertEqual(palette["rgb(255, 255, 255)"], "rgb(24, 33, 42)")
            self.assertEqual(palette["rgb(238, 242, 245)"], "rgb(36, 49, 60)")
            self.assertEqual({(s["property"], color(s["value"])) for s in t["pageSet"]},
                             {("background-color", "rgb(24, 33, 42)"), ("color", "rgb(238, 242, 245)")})
            back = contract(dark, light)
            # The light page color is inherited from its root; the background is removed.
            self.assertEqual({(s["property"], s["value"] and color(s["value"])) for s in back["pageSet"]},
                             {("background-color", None), ("color", "rgb(23, 33, 43)")})
            self.assertIn("#18212a", back["residue"])
            # The dark page color is the light code background, so it is no residue.
            self.assertNotIn("#eef2f5", back["residue"])
            self.assertEqual(sorted(map(color, t["residue"])),
                             ["rgb(23, 33, 43)", "rgb(255, 255, 255)", "rgb(7, 92, 133)"])

    def test_five_themes_both_styles(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            for style in ("fixture", "custom"):  # The roles style is for the role contract only.
                dirs = {t: theme_dir(root, t, style=style) for t in geometry.THEMES}
                for primary in ("light", "dark"):
                    for theme in geometry.THEMES:
                        if theme != primary:
                            t = contract(dirs[primary], dirs[theme])
                            self.assertTrue(t["palette"], (style, primary, theme))
                with self.assertRaisesRegex(Refused, "layout-affecting"):
                    contract(dirs["light"], theme_dir(root, "wide", style=style))
            # Custom style maps the code border color too.
            custom = {t: root / f"{t}-custom-none" for t in ("light", "dark")}
            palette = {color(a): color(b) for a, b in contract(custom["light"], custom["dark"])["palette"]}
            self.assertEqual(palette[color("#9aa7b3")], color("#4b5a68"))

    def test_existing_fixture_themes_unchanged(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "print_index.css").write_text("/* control */")
            for theme in ("light", "dark", "wide"):
                ours, base = root / f"ours-{theme}", root / f"base-{theme}"
                ours.mkdir()
                base.mkdir()
                geometry.sources(ours, root, 16, theme, 8)
                geometry.generate(base, root, 16, theme, 8)
                self.assertEqual((ours / "layout.css").read_text(), (base / "layout.css").read_text())

    def test_layout_and_content_changes_refused(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            light, dark = theme_dir(root, "light"), theme_dir(root, "dark")
            css = (dark / "layout.css").read_text()
            for extra in ("pre { border-width: 2px; }", "h3 { font-family: serif; }",
                          'h3::before { content: "Dark "; }', "pre { background: url(dark.png); }"):
                (dark / "layout.css").write_text(css + "\n" + extra + "\n")
                with self.assertRaisesRegex(Refused, "layout-affecting"):
                    contract(light, dark)
            (dark / "layout.css").write_text(css)
            (dark / "book.html").write_text(HTML.replace("<body>", "<body><p>x</p>"))
            with self.assertRaisesRegex(Refused, "beyond image sources"):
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


class Images(unittest.TestCase):
    def test_image_map(self):
        a = '<img src="a-light.svg"><img src="b.png"><img src="a-light.svg">'
        self.assertEqual(image_map(a, a.replace("light", "dark")), {"a-light.svg": "a-dark.svg"})
        with self.assertRaisesRegex(Refused, "maps to both"):
            image_map(a, '<img src="a-dark.svg"><img src="b.png"><img src="a-other.svg">')
        with self.assertRaisesRegex(Refused, "beyond image sources"):
            image_map(a, a.replace('<img src="b.png">', '<img src="b.png" alt="x">'))
        with self.assertRaisesRegex(Refused, "relative path"):
            image_map(a, a.replace("a-light.svg", "../a.svg"))

    def test_themed_images(self):
        for kind in ("svg", "png"):
            with tempfile.TemporaryDirectory() as tmp:
                root = Path(tmp)
                light, dark = theme_dir(root, "light", kind), theme_dir(root, "dark", kind)
                t = contract(light, dark)
                self.assertEqual(t["images"], {f"pulse-light.{kind}": f"pulse-dark.{kind}"})
                self.assertNotEqual((light / f"pulse-light.{kind}").read_bytes(),
                                    (dark / f"pulse-dark.{kind}").read_bytes())
                if kind == "svg":
                    svg = (dark / "pulse-dark.svg").read_text()
                    (dark / "pulse-dark.svg").write_text(svg.replace('width="180"', 'width="190"'))
                else:
                    png = bytearray((dark / "pulse-dark.png").read_bytes())
                    png[19] = 200  # Width 200 (the CRC is not checked here).
                    (dark / "pulse-dark.png").write_bytes(bytes(png))
                with self.assertRaisesRegex(Refused, "intrinsic size"):
                    contract(light, dark)

    def test_png_and_jpeg_sizes(self):
        png = appearance.pulse_png("#123456")
        self.assertEqual(appearance.image_size("p.png", png)[:3], ("png", 180, 40))
        jpeg = b"\xff\xd8\xff\xe0\x00\x04ab\xff\xc0\x00\x0b\x08\x00\x28\x00\xb4\x01\x01\x11\x00"
        self.assertEqual(appearance.image_size("p.jpg", jpeg), ("jpeg", 180, 40))
        exif = b"\xff\xd8\xff\xe1\x00\x08Exif\x00\x00" + jpeg[2:]
        with self.assertRaisesRegex(Refused, "EXIF"):
            appearance.image_size("p.jpg", exif)
        with self.assertRaisesRegex(Refused, "unsupported"):
            appearance.image_size("p.gif", b"GIF89a")


class Units(unittest.TestCase):
    def test_wrapper_skips_measuring_renders(self):
        import os
        import subprocess
        import geometry_units
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            script = geometry_units.wrapper(root, dict(report="pl4-run.json", derived=[]))
            self.assertTrue(os.access(script, os.X_OK))
            text = script.read_text()
            self.assertIn('*-measure*) exec', text)
            self.assertIn("PL4_SPEC=", text)
            self.assertEqual(subprocess.run(["sh", "-n", str(script)]).returncode, 0)


class ReusedAssembly(unittest.TestCase):
    def graph(self, **changes):
        from types import SimpleNamespace
        objects = {
            "trailer": {"value": {"/Root": "1 0 R", "/ID": ["b:00", "b:00"]}},
            "obj:1 0 R": {"value": {"/Type": "/Catalog", "/Pages": "2 0 R"}},
            "obj:3 0 R": {"stream": {"dict": {"/Length": 10, "/Filter": "/FlateDecode"}}},
            "obj:4 0 R": {"value": {"/S": "/P", "/K": [0, 1], "/ID": "u:u3-node00000012"}},
            "obj:5 0 R": {"value": {"/CreationDate": "u:D:20261218000000+00'00'"}},
        }
        for key, value in changes.items():
            objects[key.replace("_", " ").replace("obj ", "obj:")] = value
        return SimpleNamespace(header={"maxobjectid": 5}, objects=objects)

    def test_only_streams_and_volatile_values_may_differ(self):
        import geometry_units as gu
        a = self.graph()
        b = self.graph(**{"obj_3_0_R": {"stream": {"dict": {"/Length": 99, "/Filter": "/FlateDecode"}}},
                          "obj_4_0_R": {"value": {"/S": "/P", "/K": [0, 1], "/ID": "u:u3-node00000099"}},
                          "obj_5_0_R": {"value": {"/CreationDate": "u:D:20261219000000+00'00'"}}})
        b.objects["trailer"] = {"value": {"/Root": "1 0 R", "/ID": ["b:11", "b:11"]}}
        self.assertEqual(gu.stage_differences(a, b), [])
        c = self.graph(**{"obj_4_0_R": {"value": {"/S": "/P", "/K": [0, 2], "/ID": "u:u3-node00000012"}}})
        self.assertTrue(gu.stage_differences(a, c))  # A marked-content ID moved.
        d = self.graph(**{"obj_3_0_R": {"stream": {"dict": {"/Length": 10, "/Filter": "/DCTDecode"}}}})
        self.assertTrue(gu.stage_differences(a, d))
        e = self.graph()
        e.header = {"maxobjectid": 6}
        self.assertTrue(gu.stage_differences(a, e))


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
