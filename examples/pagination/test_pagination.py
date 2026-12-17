import tempfile
import unittest
from pathlib import Path

from benchmark import expectations
from fixture import manuscript, generate, SCALES
from profile_run import rss


class Pagination(unittest.TestCase):
    def test_bounded_repeatable(self):
        for scale in SCALES:
            text = manuscript(scale)
            self.assertEqual(text, manuscript(scale))
            self.assertEqual(text.count("Station "), scale - 8)
            self.assertEqual(text.count("[#unit-"), 8)
            self.assertEqual(text.count("((Sensor "), 8)
            self.assertIn("record(samples[23])", text)
        with self.assertRaises(ValueError):
            manuscript(2001)

    def test_theme_scope(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp)
            (path / "print_index.css").write_text("/* control */")
            styles, sources = [], set()
            for theme in ["light", "dark", "wide"]:
                generate(path, path, 16, theme)
                sources.add((path / "book.adoc").read_bytes())
                styles.append((path / "layout.css").read_text())
            self.assertEqual(len(sources), 1)
            self.assertEqual(len(set(styles)), 3)
            self.assertIn("size: A4", styles[-1])
            with self.assertRaises(ValueError):
                generate(path, path, 16, "unknown")

    def test_process_tree(self):
        self.assertEqual(rss(7, "4 1 20\n7 1 10\n8 7 100\n9 8 300"), 410)
        self.assertEqual(rss(5, "4 1 100"), 0)

    def test_index_rejections(self):
        with self.assertRaises(ValueError):
            expectations(["Index", "Index"], {}, 14571)
        with self.assertRaises(ValueError):
            expectations(["Index"], {"entries": []}, 14571)


if __name__ == "__main__":
    unittest.main()
