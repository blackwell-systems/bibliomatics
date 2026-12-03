import tempfile
import unittest
from pathlib import Path

from technical_book_toolkit.policy import Diagnostic, Policy, evaluate, read_baseline, write_baseline


class PolicyTest(unittest.TestCase):
    def test_legacy_and_profiles(self):
        self.assertEqual(Policy({}).severity("prose"), "error")
        self.assertEqual(Policy({"profile": "compatibility-v1"}).severity("prose"), "warning")
        self.assertEqual(Policy({"profile": "compatibility-v1"}).severity("concepts"), "off")
        self.assertEqual(Policy({"profile": "strict-v1"}).severity("example-manifest"), "error")

    def test_invalid_policy(self):
        for cfg in ({"profile": "strict"}, {"schema_version": 2},
                    {"rules": {"proes": "off"}}, {"rules": {"integrity": "warning"}}):
            with self.assertRaises(ValueError):
                Policy(cfg)
        with self.assertRaises(ValueError):
            Policy({"profile": "strict-v1"}).validate_required({})

    def test_ratchet_counts_and_lines(self):
        p = Policy({"profile": "compatibility-v1"})
        a = Diagnostic("prose", "warning", "ch.adoc:7", "em dash", "section", "same text")
        b = Diagnostic("prose", "warning", "ch.adoc:30", "em dash", "section", "same text")
        self.assertEqual(a.fingerprint, b.fingerprint)
        baseline = {a.fingerprint: 1}
        self.assertEqual(evaluate(p, [b], baseline)["blocking"], 0)
        self.assertEqual(evaluate(p, [a,b], baseline)["blocking"], 1)
        self.assertEqual(evaluate(p, [], baseline)["blocking"], 1)
        different = Diagnostic("prose", "warning", "ch.adoc:30", "em dash", "section", "new text")
        self.assertEqual(evaluate(p, [a,different], baseline)["blocking"], 1)

    def test_hard_rule_never_suppressed(self):
        p = Policy({})
        a = Diagnostic("integrity", "error", "book:1", "missing file")
        self.assertGreater(evaluate(p, [a], {a.fingerprint: 1})["blocking"], 0)

    def test_baseline_file(self):
        p = Policy({"profile": "compatibility-v1"})
        a = Diagnostic("prose", "warning", "book:1", "forbidden word")
        with tempfile.TemporaryDirectory() as t:
            path = Path(t) / "baseline.json"
            write_baseline(path, p, [a])
            self.assertEqual(read_baseline(path, p), {a.fingerprint: 1})
            with self.assertRaises(FileExistsError):
                write_baseline(path, p, [a])
            with self.assertRaises(ValueError):
                read_baseline(path, Policy({}))
