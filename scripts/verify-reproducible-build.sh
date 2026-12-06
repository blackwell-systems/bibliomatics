#!/usr/bin/env bash
# Public regression: exact clean Git revision, same native build environment.
set -euo pipefail
root=$(git rev-parse --show-toplevel)
rev=$(git -C "$root" rev-parse HEAD)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
for name in a different-checkout; do
  git clone -q --no-hardlinks --no-checkout "$root" "$work/$name"
  git -C "$work/$name" checkout -q --detach "$rev"
  (
    cd "$work/$name"
    test -z "$(git status --porcelain)"
    mkdir -p build
    CGO_ENABLED=0 go build -trimpath -buildvcs=true -o build/bibliomatics ./cmd/bibliomatics
    go version -m build/bibliomatics | grep -F "vcs.revision=$rev"
    go version -m build/bibliomatics | grep -F 'vcs.modified=false'
  )
done
cmp "$work/a/build/bibliomatics" "$work/different-checkout/build/bibliomatics"
# A minimal sealed synthetic plan tests the actual freshness contract, not
# merely equal bytes. Keep its source and generated run in ignored build/.
for name in a different-checkout; do
  cat > "$work/$name/build/repro-plan.json" <<'JSON'
{"schema_version":1,"edition":"repro","command":["sh","-c","mkdir \"$1\" && printf 'verified\\n' > \"$1/result.txt\"","fixture","{output}"],"inputs":["build/bibliomatics"],"optional_inputs":[],"required_artifacts":["result.txt"]}
JSON
done
(
  cd "$work/a"
  build/bibliomatics evidence run --root . --plan build/repro-plan.json --run-dir build/repro-run
)
cp -R "$work/a/build/repro-run" "$work/different-checkout/build/repro-run"
(
  cd "$work/different-checkout"
  build/bibliomatics evidence verify --root . --plan build/repro-plan.json --run-dir build/repro-run
)
