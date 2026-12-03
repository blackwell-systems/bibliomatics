#!/usr/bin/env bash
set -euo pipefail

# Maintainer-only import. No commit, push or release operation.
repo=blackwell-systems/bibliomatics
if [[ $# != 1 ]] || [[ ! "$1" =~ ^[0-9]+$ ]]; then
  echo "Usage: bash scripts/import-studio-captures.sh SUCCESSFUL_MAIN_RUN_ID" >&2
  exit 2
fi
run=$1
cd "$(git rev-parse --show-toplevel)"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

gh run view "$run" --repo "$repo" --json conclusion,status,headBranch,headSha,event,workflowName,url > "$tmp/run.json"
python3 - "$tmp/run.json" <<'PY'
import json, re, sys
with open(sys.argv[1], encoding="utf-8") as f:
    r = json.load(f)
if (r["status"], r["conclusion"], r["headBranch"], r["event"], r["workflowName"]) != (
    "completed", "success", "main", "push", "Versioned binary release"
):
    raise SystemExit("Require a successful main-branch integrated push rehearsal")
if not re.fullmatch(r"[0-9a-f]{40}", r["headSha"]):
    raise SystemExit("Invalid source commit")
PY
sha=$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["headSha"])' "$tmp/run.json")
git merge-base --is-ancestor "$sha" HEAD
# Conservative freshness check: require the source and fixture to match.
git diff --quiet "$sha" -- internal cmd examples/acceptance .github/workflows/publishing-acceptance.yml || {
  echo "Capture source differs from current relevant files; use fresh acceptance" >&2
  exit 1
}
gh run download "$run" --repo "$repo" --name public-publishing-acceptance --dir "$tmp/artifact"
python3 - "$tmp" "$run" <<'PY'
import hashlib, json, pathlib, shutil, struct, sys
tmp = pathlib.Path(sys.argv[1])
run = int(sys.argv[2])
source = json.loads((tmp / "run.json").read_text())
names = ["overview", "readiness", "editions", "concepts", "coverage", "impact"]
records = []
stage = tmp / "reviewed"
stage.mkdir()
for view in names:
    name = f"studio-{view}.png"
    path = tmp / "artifact" / "build" / name
    if not path.is_file() or path.is_symlink():
        raise SystemExit(f"Missing required capture: {name}")
    if not 33 <= path.stat().st_size <= 8 * 1024 * 1024:
        raise SystemExit(f"Invalid capture size: {name}")
    raw = path.read_bytes()
    if raw[:16] != b"\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR":
        raise SystemExit(f"Invalid PNG header: {name}")
    width, height = struct.unpack(">II", raw[16:24])
    if (width, height) != (1280, 900):
        raise SystemExit(f"Unexpected viewport: {name}")
    records.append({"file": name, "bytes": len(raw), "sha256": hashlib.sha256(raw).hexdigest(),
                    "width": width, "height": height})
    (stage / name).write_bytes(raw)
manifest = {"schema_version": 1, "repository": "blackwell-systems/bibliomatics",
            "run_id": run, "commit": source["headSha"], "run_url": source["url"],
            "fixture": "examples/acceptance", "captures": records}
(stage / "provenance.json").write_text(json.dumps(manifest, indent=2) + "\n")
dest = pathlib.Path("assets/screenshots")
if dest.is_symlink() or dest.parent.is_symlink():
    raise SystemExit("Refuse symlink destination")
dest.mkdir(parents=True, exist_ok=True)
for p in stage.iterdir():
    target = dest / p.name
    if target.is_symlink() or (target.exists() and not target.is_file()):
        raise SystemExit(f"Refuse unsafe destination: {target}")
for p in stage.iterdir():
    shutil.copyfile(p, dest / p.name)
PY
echo "Imported six exact public-fixture captures. Review images and provenance before committing."
git status --short -- assets/screenshots
