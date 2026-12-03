import json
import os
import re
import shutil
import subprocess
import tempfile
import unittest
from pathlib import Path

from technical_book_toolkit.adapters import LanguageRegistry
from technical_book_toolkit.bookcheck import Check


class ExtraAdapterTest(unittest.TestCase):
    def test_commands(self):
        registry = LanguageRegistry({"node": {}, "rust": {}})
        self.assertEqual(registry.command({"language": "node", "action": "test", "args": ["demo.test.js"]})[1],
                         ["node", "--test", "demo.test.js"])
        self.assertEqual(registry.command({"language": "rust", "action": "check"})[1],
                         ["cargo", "check"])
        with self.assertRaises(ValueError):
            registry.command({"language": "node", "args": ["-e", "42"]})

    @unittest.skipUnless(shutil.which("node"), "Node is unavailable")
    def test_node_run(self):
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            (root / "demo.js").write_text("console.log('node');\n")
            (root / "out").write_text("node\n")
            version = subprocess.check_output(["node", "--version"], text=True).strip()[1:]
            self.run_example(root, {"node": {"version": version}},
                             {"language": "node", "args": ["demo.js"], "sources": ["demo.js"]})

    @unittest.skipUnless(shutil.which("cargo") and shutil.which("rustc"), "Rust is unavailable")
    def test_rust_run(self):
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            (root / "src").mkdir()
            (root / "src/main.rs").write_text('fn main() { println!("rust"); }\n')
            (root / "Cargo.toml").write_text('[package]\nname="demo"\nversion="0.1.0"\nedition="2021"\n')
            (root / "out").write_text("rust\n")
            version = subprocess.check_output([os.environ.get("RUSTC") or "rustc", "--version"], text=True).split()[1]
            if not re.fullmatch(r"\d+\.\d+\.\d+", version):
                self.skipTest("prerelease compiler")
            self.run_example(root, {"rust": {"version": version}},
                             {"language": "rust", "args": ["--offline", "--quiet"], "sources": ["src/main.rs"]})

    def run_example(self, root, languages, row):
        (root / "examples.json").write_text(json.dumps([{
            "id": "demo", "stdout": "out", "timeout": 120, **row}]))
        check = Check(root, {"examples": "examples.json", "languages": languages})
        check.examples(True, True)
        self.assertEqual(check.errors, [])
