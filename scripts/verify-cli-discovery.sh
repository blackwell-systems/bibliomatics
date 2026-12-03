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

# Shell syntax and pure Go matcher behavior.
for shell in zsh fish powershell; do
  "$bin" completion --shell "$shell" > "build/cli-discovery/bibliomatics.$shell"
done
"$bin" completion --candidates -- jobs run --ke | grep -Fx -- --key
test -z "$("$bin" completion --candidates -- jobs list --ke)"
test -z "$("$bin" completion --candidates -- check --root '')"
test -z "$("$bin" completion --candidates -- render-cache -- echo --)"
zsh -n build/cli-discovery/bibliomatics.zsh
fish -n build/cli-discovery/bibliomatics.fish
pwsh -NoProfile -NonInteractive -Command '$errors = $null; $tokens = $null; [System.Management.Automation.Language.Parser]::ParseFile((Join-Path (Get-Location) "build/cli-discovery/bibliomatics.powershell"), [ref]$tokens, [ref]$errors) | Out-Null; if ($errors.Count -ne 0) { $errors; exit 1 }'

# Execute shell-specific adapters on real interpreters.
set -x Only the static
# discovery endpoint is involved; no book root or runtime is configured.
export PATH="$(dirname "$(realpath "$bin")"):$PATH"
zsh -fx <<'ZSH'
compdef() { :; }
compadd() { shift; print -rl -- "$@"; }
source build/cli-discovery/bibliomatics.zsh
words=(bibliomatics jobs run --ke)
CURRENT=4
PREFIX=--ke
hits=$(_bibliomatics_complete)
if [[ "$hits" != --key ]]; then print -u2 -- "Zsh run completion: $hits"; exit 1; fi
words=(bibliomatics jobs list --ke)
test -z "$(_bibliomatics_complete)" || exit 1
words=(bibliomatics check --root '')
PREFIX=''
test -z "$(_bibliomatics_complete)" || exit 1
ZSH
echo 'Testing Fish run completion'
fish --no-config -c 'source build/cli-discovery/bibliomatics.fish; complete -C "bibliomatics jobs run --ke"' | tee build/cli-discovery/fish-run-completion.txt | grep -Fx -- --key
test -z "$(fish --no-config -c 'source build/cli-discovery/bibliomatics.fish; complete -C "bibliomatics jobs list --ke"')"
echo 'Testing PowerShell argument completion'
pwsh -NoProfile -NonInteractive -Command '
  $ErrorActionPreference = "Stop"
  $PSNativeCommandArgumentPassing = "Standard"
  . ([scriptblock]::Create((Get-Content -Raw build/cli-discovery/bibliomatics.powershell)))
  $line = "bibliomatics jobs run --ke"
  $hits = (TabExpansion2 $line $line.Length).CompletionMatches.CompletionText
  if ($hits -notcontains "--key") { throw "Missing run completion: $hits" }
  $line = "bibliomatics jobs list --ke"
  $hits = (TabExpansion2 $line $line.Length).CompletionMatches.CompletionText
  if ($hits -contains "--key") { throw "Run flag leaked to list" }
  $line = "bibliomatics check --root book --rel"
  $hits = (TabExpansion2 $line $line.Length).CompletionMatches.CompletionText
  if ($hits -notcontains "--release") { throw "Missing completion after value: $hits" }
'
