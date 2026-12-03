import json
import shutil
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

from technical_book_toolkit.adapters import Adapter, LanguageRegistry, version_matches
from technical_book_toolkit.bookcheck import Check


class AdapterTest(unittest.TestCase):
    def test_versions(self):
        self.assertTrue(version_matches("3.14.2", "3.14"))
        self.assertFalse(version_matches("3.14.2", "3.1"))
        self.assertFalse(version_matches("1.27.1", "1.27.0"))
        with self.assertRaises(ValueError):
            version_matches("3.14", "latest")

    def test_command_and_alias(self):
        registry = LanguageRegistry({"py": {"adapter": "python"}, "go": {}})
        _, command = registry.command({"command": ["echo", "hi"]})
        self.assertEqual(command, ["echo", "hi"])
        _, command = registry.command({"language": "py", "action": "module", "args": ["unittest"]})
        self.assertEqual(command, [sys.executable, "-m", "unittest"])
        _, command = registry.command({"language": "go", "action": "test", "args": ["./..."]})
        self.assertEqual(command, ["go", "test", "./..."])
        for row in ({"language": "unknown", "args": ["x"]},
                    {"language": "py", "command": ["echo"]},
                    {"language": "py", "args": ["-c", "print(1)"]},
                    {"language": "go", "action": "install", "args": ["x"]}):
            with self.assertRaises(ValueError):
                registry.command(row)

    def test_custom_adapter(self):
        class Shell(Adapter):
            def command(self, row):
                return ["sh", row["script"]]
        registry = LanguageRegistry({"shell": {}}, {"shell": Shell})
        self.assertEqual(registry.command({"language": "shell", "script": "test.sh"})[1],
                         ["sh", "test.sh"])

    def test_python_example_and_version_mismatch(self):
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            (root / "demo.py").write_text("print('hello')\n")
            (root / "out.txt").write_text("hello\n")
            (root / "examples.json").write_text(json.dumps([{
                "id": "py", "sources": ["demo.py"], "language": "python",
                "action": "run", "args": ["demo.py"], "stdout": "out.txt"}]))
            version = f"{sys.version_info.major}.{sys.version_info.minor}"
            cfg = {"examples": "examples.json", "languages": {"python": {"version": version}}}
            check = Check(root, cfg)
            check.examples(True, True)
            self.assertEqual(check.errors, [])
            cfg["languages"]["python"]["version"] = "0.0"
            check = Check(root, cfg)
            check.examples(True, True)
            self.assertIn("runtime version mismatch", "\n".join(check.errors))

    @unittest.skipUnless(shutil.which("go"), "Go not installed")
    def test_go_execution(self):
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            (root / "main.go").write_text('package main\nimport "fmt"\nfunc main(){fmt.Println("go")}\n')
            (root / "out.txt").write_text("go\n")
            (root / "examples.json").write_text(json.dumps([{
                "id": "go", "sources": ["main.go"], "language": "go",
                "action": "run", "args": ["main.go"], "stdout": "out.txt", "timeout": 120}]))
            cfg = {"examples": "examples.json", "languages": {"go": {}}}
            check = Check(root, cfg)
            check.examples(True, True)
            self.assertEqual(check.errors, [])
