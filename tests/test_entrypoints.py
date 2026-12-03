"""Verify the canonical module entry points."""
import subprocess
import sys
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
CLIS = ("bookcheck", "doccheck", "indexbook", "quality", "rendercache",
        "visualcheck", "legacy_audit")


class EntrypointTest(unittest.TestCase):
    def test_module_cli_help(self):
        for name in CLIS:
            with self.subTest(module=name):
                result = subprocess.run(
                    [sys.executable, "-m", "technical_book_toolkit." + name, "--help"],
                    cwd=ROOT, capture_output=True, text=True,
                )
                self.assertEqual(result.returncode, 0, result.stderr)
                self.assertIn("usage:", result.stdout)
