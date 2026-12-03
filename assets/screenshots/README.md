# Studio screenshot assets

Only real public synthetic fixture captures belong here. This directory intentionally starts without PNGs; the accepted workflow must produce all six before import.

Run `bash scripts/import-studio-captures.sh SUCCESSFUL_MAIN_RUN_ID` from a checkout of the current main branch with GitHub CLI authentication and Python 3. The import refuses non-successful/non-main runs, stale relevant source files, missing captures, wrong dimensions and unexpected PNG headers. It records the exact run, source commit, image sizes and SHA-256 hashes. It never commits or pushes.

Visually review every image before committing. No private content or launch credential should appear. Do not mistake provenance for a visual/accessibility acceptance claim. See [demonstrations](../../docs/demonstrations.md).
