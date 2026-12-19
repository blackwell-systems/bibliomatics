import os
import re
import tempfile
import unittest

import units_cases

WORKFLOW = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "..", ".github", "workflows", "pagination-baseline.yml")


def units_driver_job():
    """The text of the units-driver job in the pagination workflow."""
    text = open(WORKFLOW, encoding="utf-8").read()
    start = text.index("\n  units-driver:\n")
    end = re.compile(r"\n  [A-Za-z0-9_-]+:\n").search(text, start + 1)
    return text[start:end.start() if end else len(text)]


def run_step(job, name):
    """The run script of the named step."""
    start = job.index("- name: " + name)
    end = job.find("\n      - ", start + 1)
    return job[start:end if end >= 0 else len(job)]


def accepted_outputs(script, edits):
    """The case names units_acceptance.py writes in a run script, with the
    $edit loop expanded to edits and per-design outputs kept as patterns."""
    names = []
    for m in re.finditer(r"\baccept\b(?:[^\n]|\\\n)*?--out \"?build/units/([^\s\"]+)", script):
        name = m.group(1)
        if name == "$edit":
            names.extend(edits)
        else:
            names.append(name)
    return names


class RequiredCasesTest(unittest.TestCase):
    def test_full_run_requires_every_case_and_each_design(self):
        with tempfile.TemporaryDirectory() as root:
            for d in ("d-folios", "d-trim-grow", "d-broken"):
                os.makedirs(os.path.join(root, d))
            for d in ("d-trim-grow", "d-folios"):
                open(os.path.join(root, d, "result.json"), "w").close()
            for value in ("", "0", "true"):
                self.assertEqual(units_cases.required_cases(units_cases.is_profile(value), root),
                                 list(units_cases.FULL) + ["d-folios", "d-trim-grow"])

    def test_profile_requires_exactly_the_timing_cases(self):
        with tempfile.TemporaryDirectory() as root:
            os.makedirs(os.path.join(root, "d-folios"))
            open(os.path.join(root, "d-folios", "result.json"), "w").close()
            self.assertEqual(units_cases.required_cases(units_cases.is_profile("1"), root),
                             ["cold", "noop", "grow", "grow-draft", "grow-draft-both",
                              "length", "length-draft", "length-draft-both"])

    def test_lists_match_the_workflow_cases(self):
        script = run_step(units_driver_job(), "Build the edition from units")
        stop = script.index('if [ "$PROFILE" = 1 ]; then exit')
        edits = re.search(r"for edit in ([a-z -]+); do", script).group(1).split()
        before = accepted_outputs(script[:stop], edits)
        after = accepted_outputs(script[stop:], edits)
        # Every case a profile writes is required of it, and nothing else.
        self.assertEqual(sorted(before), sorted(units_cases.PROFILE))
        # A full run requires every named case it writes; per-design outputs
        # are the d-* cases found by the summary.
        named = [n for n in before + after if not n.startswith("d-")]
        self.assertEqual(sorted(named), sorted(units_cases.FULL))
        self.assertTrue(all(n.startswith("d-$design") for n in after if n.startswith("d-")))

    def test_summary_uses_the_required_cases(self):
        summary = run_step(units_driver_job(), "Summarize and require every gate")
        self.assertIn('units_cases.py --profile "$PROFILE"', summary)
        self.assertNotRegex(summary, r'cases="cold')


if __name__ == "__main__":
    unittest.main()
