# Guides

Select a guide below.

- [Agent workflows](agent-workflows.md)
- [Studio workbench](studio.md)
- [Demonstration captures](demonstrations.md)
- [Executable examples and language adapters](adapters.md)
- [Print indexes](print-index.md)
- [Editorial records: claims, findings, reviews and source lint](editorial-records.md)
- [PDF verification and multi-theme review](pdf-verification.md)
- [Quality reports](quality.md)

## Rendering

Bibliomatics runs your own renderer and checks what it produces. The previews below are opt-in and verified only on synthetic fixtures.

- [Rendering](rendering.md): the render cache, visual and edition comparisons, trusted batch plans (`render-cache --plan`: dependencies, resource classes, memory-aware admission, process ownership and stable ports), several appearances from one layout (`appearances`, including the renderer driver and `derive: "roles"`) and incremental layout units (`units`).
- [Renderer maintenance: new Vivliostyle and Chrome releases](renderer-maintenance.md): what is pinned, how to prove and add a new Vivliostyle or Chrome for Testing version, what to do on a security release and when equivalence fails.

Design notes behind these commands, for maintainers:

- [Parallel and incremental pagination research roadmap](../architecture/parallel-pagination-roadmap.md): the PL0 to PL6 phases, findings to date and the research patch ledger.
- [Geometry reuse: one layout, many appearances](../architecture/geometry-reuse-design.md): the appearance contract, in-browser gates and evidence behind `appearances`.
- [Renderer driver](../architecture/renderer-driver-design.md): driving the unmodified Vivliostyle viewer without the CLI, the equivalence plan and masking set, the role-based sentinel transform and the components on each path.
- [Incremental layout units](../architecture/incremental-units-design.md): the unit contract, reconciliation, assembly, cache identity and units with appearances behind `units`.
- [Verification performance](../architecture/verification-performance-design.md): measurements of the PDF checks at scale and the plan to make them faster, reusable and parallel without changing any verdict ([#54](https://github.com/blackwell-systems/bibliomatics/issues/54)).

## Advanced operator previews

Not required for normal publication checks. Explicit opt-in only; preserve experimental deployment and authority limits.

- [Optional Linux parser jobs](operator-jobs.md)
- [Optional rootless Podman setup](podman-operator-setup.md)
- [Experimental offline migration](persistence-migration.md)
- [Persistence profiles and compatibility](../architecture/persistence-profiles.md)
- [SQLite operator](../../storage/sqlite/CLI-PREVIEW.md), [PostgreSQL operator](../../storage/postgres/CLI-PREVIEW.md), [AWS operator](../../storage/aws/CLI-PREVIEW.md)

[Documentation home](../README.md)
