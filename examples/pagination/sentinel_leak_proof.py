"""Prove the printed-PDF sentinel scan on a real leak.

Renders the roles fixture (whose list markers, ::before and ::after take
role colors through var()) with an older bibliomatics that predates the
marker fix, so its derived prints paint list markers in the role sentinel,
then runs the current `appearances verify` on that manifest, which must
report the printed sentinel colors. Run on a hosted runner only
(.github/workflows/sentinel-leak-proof.yml). The recorded proof is run
50282119825; the pre-fix revision it built is not renderable in the
published history (see docs/history/rewrite-2026-12-18.tsv).
"""
import argparse
import json
from pathlib import Path
import subprocess

import benchmark
import geometry
from appearances_acceptance import THEMES, config


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--browser", type=Path, required=True)
    parser.add_argument("--out", type=Path, required=True)
    parser.add_argument("--old-tool", type=Path, required=True, help="bibliomatics before the marker fix")
    parser.add_argument("--tool", type=Path, required=True, help="the current bibliomatics")
    parser.add_argument("--renderer", type=Path, required=True)
    parser.add_argument("--scale", type=int, choices=geometry.SCALES, default=16)
    parser.add_argument("--chapters", type=int, default=8)
    parser.add_argument("--port", type=int, default=14571)
    args = parser.parse_args()
    benchmark.use_renderer(geometry.RENDERER)
    out = args.out.resolve()
    out.mkdir()
    assets = out / "assets"
    subprocess.run([str(args.tool), "assets", "--dir", str(assets)], check=True)
    for theme in THEMES:
        geometry.prepare(out / f"roles-{theme}", assets, args.scale, theme, args.chapters, dict(stages=[]), "svg", "roles")
    cfg = config(out / "roles.json", args.renderer.resolve(), args.browser.resolve(), args.port,
                 [(t, out / f"roles-{t}") for t in THEMES], out / "roles-out", engine="driver", derive="roles")
    old = subprocess.run([str(args.old_tool), "appearances", "render", "--config", str(cfg), "--manifest",
                          str(out / "old-manifest.json")], capture_output=True, text=True)
    manifest = json.loads(old.stdout) if old.stdout.strip() else {}
    new = subprocess.run([str(args.tool), "appearances", "verify", "--config", str(cfg), "--manifest",
                          str(out / "old-manifest.json")], capture_output=True, text=True)
    verify = json.loads(new.stdout) if new.stdout.strip() else {}
    leaks = [f for f in verify.get("findings", []) if "sentinel colors printed" in f]
    derived = [a["name"] for a in manifest.get("appearances", []) if a.get("method") in ("primary", "derived")]
    report = dict(old_exit=old.returncode, old_passed=manifest.get("passed"), printed_by_role=derived,
                  verify_exit=new.returncode, verify_passed=verify.get("passed"), leaks=leaks,
                  findings=verify.get("findings", [])[:20],
                  passed=bool(derived) and len(leaks) == len(derived) and verify.get("passed") is False)
    benchmark.save(out / "report.json", report)
    print(json.dumps(report, indent=2))
    if not report["passed"]:
        raise SystemExit("the scan did not report the old build's printed sentinels")


if __name__ == "__main__":
    main()
