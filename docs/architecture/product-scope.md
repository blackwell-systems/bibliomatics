# Initial product scope and complexity budget

This product-minimization decision is integrated into main through PR #3 (ef43646), not a release claim or hosted architecture implementation. It follows [ADR 0002](decisions/0002-product-scope.md) and the [verified package audit](dependency-audit.md).

## Product surface

The first product is a local-first technical publication engineering toolkit: check a manuscript, run explicitly trusted examples, inspect semantic relationships and coverage, verify outputs, and review receipt-bound findings through CLI, Studio or optional read-only MCP. Ordinary editors, Git and CI own source changes and release decisions.

| Capability | Initial product disposition | Cost or constraint |
| --- | --- | --- |
| Semantic model, verification, coverage, evidence, native graph | Core; maintain and improve for real use | Native binary; Docker/Asciidoctor for manuscript checks; language and PDF tools only where needed |
| CLI and local Studio | Core experience; Studio remains preview | Browser for Studio; no database or cloud |
| Read-only MCP | Optional product interface, not required for local agent authoring | Separate SDK module, named-client acceptance for this preview |
| A3 reference workflow | Product validation | Real agent evaluation outstanding |
| A4 proposals, staging, review and decisions | Retain internally; no public write or approval authority | Trusted workspace and exact evidence; review storage before expansion |
| Filesystem jobs and restricted Docker/Podman, G2 | Advanced opt-in operator preview; maintenance only | Verified Linux profiles, explicit authority and host requirements |
| SQLite, PostgreSQL and AWS provider modules | Advanced opt-in experiments; maintenance only | Separate executables, toolchains and provider prerequisites; deployment gates remain |
| Provider migration, custom revision storage | Freeze expansion; retain tested behavior | Existing maintenance burden; reconsider only against a concrete workflow |
| Graph encoding study | Archived | No production codec |
| Desktop shell, general agent runtime, distributed execution, hosted service | Deferred | No implementation commitment |

## Local versus hosted

Publication semantics and evidence contracts should remain reusable wherever the work executes. Local source, history and ordinary review remain Git/editor workflows. Operational job persistence is distinct from publication revision retention. Remote state storage is not remote execution, multi-user access or tenant isolation. A hosted product would require separately designed identity, tenancy, collaboration and worker boundaries; managed infrastructure may replace some local runtime responsibilities. Do not build them in anticipation of demand or make remote providers a condition of using the local toolkit.

## Complexity budget

A first-time author should not need to learn job recovery, database selection, migration, resource envelopes or revision ledgers. Keep advanced documentation discoverable through an explicit operator path, not the default onboarding sequence. Preserve authority, evidence, negative tests and optional module isolation. Do not hide commands or remove behavior solely to shorten a list.

Before expanding a subsystem, identify a real consumer problem, its simplest existing-tool alternative, the new maintenance and installation costs, and an executable acceptance fixture. Reject speculative work without those inputs. No new provider, migration route, distributed scheduler, custom revision mechanism, transmission format or cloud service during the feature freeze. Safety fixes and demonstrated usability/correctness defects are in scope. Removing working code requires a separate decision based on measured maintenance or user cost.

## Next acceptance, not another architecture project

1. Complete: consolidation merged after acceptance. Maintain the infrastructure feature freeze.
2. Observe a first-time author installing, verifying and inspecting the public example; record actual friction and time, not invented targets.
3. Complete an evidence-backed correction in a substantial publication with a real CLI-capable agent and ordinary Git review. Independently verify a named MCP client for the optional preview; neither MCP expansion nor named-client acceptance is a prerequisite for validating CLI authoring. Determine what Studio proposal review actually needs.
4. Complete release review. Keep provider-specific deployment gates separate from ordinary core use.

The source and documentation audit establishes current requirements, not a measured onboarding study or comprehensive maintenance-cost measurement. No new subsystem or service is authorized.
