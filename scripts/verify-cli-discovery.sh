#!/usr/bin/env bash
set -euo pipefail
bin=$1
mkdir -p build/cli-discovery
"$bin" commands > build/cli-discovery/commands.json
"$bin" commands --format reference > build/cli-discovery/reference.md
"$bin" completion --shell bash > build/cli-discovery/bibliomatics.bash
jq -e '.schema_version == 1 and all(.commands[]; .flags_complete == true and all(.children[]?; .flags_complete == true))' build/cli-discovery/commands.json
bash -n build/cli-discovery/bibliomatics.bash
source build/cli-discovery/bibliomatics.bash
COMP_WORDS=(bibliomatics jo)
COMP_CWORD=1
_bibliomatics_complete
test "${COMPREPLY[*]}" = jobs
COMP_WORDS=(bibliomatics jobs r)
COMP_CWORD=2
_bibliomatics_complete
test "${COMPREPLY[*]}" = "run result reconcile"
COMP_WORDS=(bibliomatics jobs run --ke)
COMP_CWORD=3
_bibliomatics_complete
test "${COMPREPLY[*]}" = --key
COMP_WORDS=(bibliomatics jobs list --ke)
COMP_CWORD=3
_bibliomatics_complete
test "${#COMPREPLY[@]}" = 0
COMP_WORDS=(bibliomatics check --root "")
COMP_CWORD=3
_bibliomatics_complete
test "${#COMPREPLY[@]}" = 0
COMP_WORDS=(bibliomatics render-cache -- echo --)
COMP_CWORD=4
_bibliomatics_complete
test "${#COMPREPLY[@]}" = 0
