"""Keep checkout-based consumers working through the package reorganization."""
import importlib
import subprocess
import sys
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
MODULES = ("adapters", "policy", "document", "bookcheck", "doccheck",
           "indexbook", "quality", "rendercache", "visualcheck")
CLIS = ("bookcheck", "doccheck", "indexbook", "quality", "rendercache", "visualcheck")


class EntrypointTest(unittest.TestCase):
    def test_old_imports_are_same_modules(self):
        for name in MODULES:
            with self.subTest(module=name):
                self.assertIs(importlib.import_module(name),
                              importlib.import_module("technical_book_toolkit." + name))

    def test_old_and_module_cli_help(self):
        for name in CLIS:
            for args in ([str(ROOT / (name + ".py"))],
                         ["-m", "technical_book_toolkit." + name]):
                with self.subTest(args=args):
                    result = subprocess.run([sys.executable, *args, "--help"],
                                            cwd=ROOT, capture_output=True, text=True)
                    self.assertEqual(result.returncode, 0, result.stderr)
                    self.assertIn("usage:", result.stdout)
