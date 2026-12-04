# Package dependency audit

Baseline: consolidation commit [f4460e4](https://github.com/blackwell-systems/bibliomatics/commit/f4460e4b2b0a6a9a49712e8873384aff79e5cdae), native Linux build. The [native workflow](https://github.com/blackwell-systems/bibliomatics/actions/runs/47276329456) completed the inventory and external-import gate; its core-dependency-audit artifact contains direct and transitive imports. The root inventory contains 27 packages (23 internal, one command, three examples).

## Observed boundaries

| Package | Direct internal dependencies | Decision |
| --- | --- | --- |
| authoring | none | Keep internal experimental primitives independent |
| evidence | workspace | Preserve evidence integrity boundary |
| persistence | none | Preserve storage contract |
| execution | none | Preserve runtime primitives |
| operations | document, persistence, workspace | Retain current orchestration boundary |
| knowledge | concepts, document, evidence, inventory, validation | Preserve native graph; review validation dependency only when a concrete consumer requires it |
| service | authoring, concepts, document, evidence, inventory, knowledge, operations, pdfverify, policy, quality, validation, workspace | Existing application composition boundary; inspect authority separately from imports |
| studio | service | Preserve shared service |
| operatorcli | operations | Preserve operator entry point |

No direct third-party imports were reported by the core gate. Authoring has no internal package imports in this build. The graph does depend transitively on execution through validation; this does not establish that graph reads execute commands. Service combines inspection and controlled operation bindings; package dependencies alone do not imply exposed authority.

The optional MCP, SQLite, PostgreSQL and AWS modules have their own dependency manifests and consume the root module from the same checkout. A future separately named hosted Go module cannot directly import root internal packages under normal Go internal visibility rules. Do not export them wholesale: choose a narrowly scoped supported API or process boundary when a concrete hosted consumer exists.

## Scope and reproduction

Run `python3 scripts/audit-go-dependencies.py` from the checkout. Optional module arguments are `mcp storage/sqlite storage/postgres storage/aws`. The current CI result covers the default Linux root build, not all build tags, test imports, optional modules or platforms. The optional module manifests were inspected separately, not enumerated by this CI run. Declared Go versions at baseline: root and SQLite 1.23, MCP 1.25.0, PostgreSQL and AWS 1.27.4. No new dependency, package relocation or authority change is justified by this baseline alone.

## Next decision

Keep existing logical boundaries, retain merged A4 and the archive of advanced candidates, and defer revision storage redesign to a concrete authoring workflow. Prioritize adoption and release gates. Do not introduce a new architecture framework or hosted service solely to enforce these observations.
