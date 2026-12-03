#!/usr/bin/env bash
# Maintainer-only, read-only inventory. No repository or runtime changes.
set -euo pipefail
export LC_ALL=C
root=$(git rev-parse --show-toplevel)
out=${1:?usage: bash scripts/name-migration-inventory.sh ABSOLUTE_NEW_OUTPUT_DIRECTORY}
case "$out" in
  /*) ;;
  *) echo "output must be an absolute path outside the checkout" >&2; exit 2 ;;
esac
# Require a new output directory and an existing canonical parent. No writes
# inside the checkout, even when called with a symlinked parent.
parent=$(cd -- "$(dirname -- "$out")" && pwd -P)
out="$parent/$(basename -- "$out")"
case "$out" in
  "$root"|"$root"/*) echo "output must be outside the checkout" >&2; exit 2 ;;
esac
mkdir -- "$out"
cd -- "$root"
git ls-files > "$out/tracked-paths.txt"
git ls-files | grep -Ei 'booktool|technical-book-toolkit|bibliomatics' > "$out/named-paths.txt" || test "$?" -eq 1
# git grep reads tracked text only, not .git, secrets outside the checkout,
# build outputs, or ignored files. Record exact lines for reviewer classification.
if git grep -n -I -i -E 'booktool|technical[ -]book[ -]toolkit|bibliomatics' -- > "$out/references.txt"; then
  :
else
  test "$?" -eq 1
fi
if git grep -l -I -i -E 'booktool|technical[ -]book[ -]toolkit|bibliomatics' -- > "$out/affected-paths.txt"; then
  :
else
  test "$?" -eq 1
fi
# The token inventory is for review, not a replacement list. For example,
# booktool://, booktool-defines, and booktool-job- are different contracts.
grep -Eoi '([[:alnum:]_.-]*booktool[[:alnum:]_.-]*|technical[ -]book[ -]toolkit|bibliomatics[[:alnum:]_.-]*)' "$out/references.txt" |
  sort | uniq -c | sort -nr > "$out/tokens.tsv" || test "$?" -eq 1
{
  printf 'commit: %s\n' "$(git rev-parse HEAD)"
  printf 'tracked paths: %s\n' "$(wc -l < "$out/tracked-paths.txt")"
  printf 'named paths: %s\n' "$(wc -l < "$out/named-paths.txt")"
  printf 'affected text paths: %s\n' "$(wc -l < "$out/affected-paths.txt")"
  printf 'matching lines: %s\n' "$(wc -l < "$out/references.txt")"
  printf '\nNamed paths:\n'
  cat "$out/named-paths.txt"
  printf '\nAffected text paths:\n'
  cat "$out/affected-paths.txt"
} > "$out/summary.txt"
