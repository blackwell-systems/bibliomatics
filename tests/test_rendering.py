import sys
import tempfile
import unittest
from pathlib import Path

from technical_book_toolkit.rendercache import render
from technical_book_toolkit.visualcheck import compare_pages, read_ppm


class RenderTest(unittest.TestCase):
    def setUp(self):
        t = tempfile.TemporaryDirectory()
        self.addCleanup(t.cleanup)
        self.root = Path(t.name)
        (self.root / "source").write_text("first")
        self.command = [sys.executable, "-c",
                        "import pathlib,sys; pathlib.Path(sys.argv[1]).write_bytes(pathlib.Path('source').read_bytes())",
                        "{output}"]

    def test_cache_invalidation(self):
        def run(identity="v1"):
            return render(self.root, ["source"], "result", self.command, identity)
        self.assertTrue(run())
        self.assertFalse(run())
        (self.root / "source").write_text("second")
        self.assertTrue(run())
        self.assertEqual((self.root / "result").read_text(), "second")
        self.assertTrue(run("v2"))
        (self.root / "result").write_text("corrupted")
        self.assertTrue(run("v2"))

    def test_failed_render_preserves_output(self):
        render(self.root, ["source"], "result", self.command, "v1")
        with self.assertRaises(ValueError):
            render(self.root, ["source"], "result",
                   [sys.executable, "-c", "pass", "{output}"], "v2")
        self.assertEqual((self.root / "result").read_text(), "first")

    def test_no_overlapping_inputs(self):
        with self.assertRaises(ValueError):
            render(self.root, ["."], "result", self.command, "v1")

    def ppm(self, name, width, height, data):
        path = self.root / name
        path.write_bytes(f"P6\n# comment\n{width} {height}\n255\n".encode() + bytes(data))
        return path

    def test_pixels_and_dimensions(self):
        a = self.ppm("a.ppm", 2, 1, [32, 0, 0, 255, 255, 255])
        b = self.ppm("b.ppm", 2, 1, [34, 0, 0, 255, 255, 255])
        self.assertEqual(read_ppm(a)[2][0], 32)
        self.assertEqual(compare_pages(a, b)["changed_fraction"], 0.5)
        self.assertEqual(compare_pages(a, b, 2)["changed_fraction"], 0)
        c = self.ppm("c.ppm", 1, 1, [0, 0, 0])
        self.assertFalse(compare_pages(a, c)["same_dimensions"])
