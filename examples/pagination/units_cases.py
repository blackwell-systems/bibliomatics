"""The units-driver cases whose result.json the workflow summary requires.

A full run requires every case the units-driver step writes; a profile
(units_profile=1) runs only the timing cases and stops, so it requires
exactly those. A profile is timing evidence, not an acceptance run.

Usage, from the directory holding the case outputs (build/units):

    python3 units_cases.py --profile "$PROFILE"

prints the required cases separated by spaces. PROFILE "1" selects the
profile; any other value (including empty) selects the full run.
"""

import argparse
import glob
import os

# Every case of a full units-driver run except the per-design d-* cases.
FULL = ("cold", "noop", "grow", "grow-draft", "grow-draft-both", "length", "length-draft", "length-draft-both",
        "x-cold", "xref-move", "digits", "x-bounded", "impact")

# The cases a profile runs before it stops.
PROFILE = ("cold", "noop", "grow", "grow-draft", "grow-draft-both", "length", "length-draft", "length-draft-both")


def is_profile(value):
    return value == "1"


def required_cases(profile, root="."):
    """The required case names, in summary order.

    A full run adds each per-design case whose result.json exists (a design
    whose control failed has none; the run step already failed for it).
    """
    if profile:
        return list(PROFILE)
    designs = sorted(os.path.basename(os.path.dirname(p)) for p in glob.glob(os.path.join(root, "d-*", "result.json")))
    return list(FULL) + designs


def main():
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--profile", default="", help='"1" for a profile run')
    ap.add_argument("--root", default=".", help="directory holding the case outputs")
    a = ap.parse_args()
    print(" ".join(required_cases(is_profile(a.profile), a.root)))


if __name__ == "__main__":
    main()
