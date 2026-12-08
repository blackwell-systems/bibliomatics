# Studio screenshot assets

Only real public synthetic fixture captures belong in this directory. The `book/` subdirectory is a recorded exception: six Studio captures of the author's own Go standard library reference (overview, Knowledge Atlas, API coverage, quality, section readiness and cross-references), published with the author's explicit permission on 2026-12-07. Its `provenance.json` records the views, capture and image hashes; views showing prose, claim text or review notes were excluded. Do not add other private material. The current six were imported from a successful main-branch release run; [provenance.json](provenance.json) records the run, source commit, sizes and SHA-256 hashes. Re-import all six together when Studio or the fixture changes.

Run `bash scripts/import-studio-captures.sh SUCCESSFUL_MAIN_RUN_ID` from a checkout of the current main branch with GitHub CLI authentication and Python 3. The import refuses non-successful/non-main runs, stale relevant source files, missing captures, wrong dimensions and unexpected PNG headers. It records the exact run, source commit, image sizes and SHA-256 hashes. It never commits or pushes.

Visually review every image before committing. No private content or launch credential should appear. Do not mistake provenance for a visual/accessibility acceptance claim. See [demonstrations](../../docs/demonstrations.md).
