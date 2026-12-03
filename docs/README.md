# Bibliomatics documentation

**Current graph priority: [native publication knowledge graph K0–K7](knowledge-graph-roadmap.md).** The [KG0–KG5 encoding study](knowledge-graph-study.md) is closed with GCF deferred. Verified research remains reproducible in its isolated module; no production GCF dependency. K0–K7 base graph, four read-only MCP graph tools and Studio adjacency exploration are merged. K7.1–K7.5 Atlas, Constellation, teaching-order and SVG/PNG export, including screenshot review refinements, passed browser, packaging and cross-platform MCP acceptance and merged at 86127b7. Supplemental coverage/editorial and native historical projection are merged at 37d0684; historical archive transport remains gated. A2 shared live-owner and G2 optional Linux/Docker/filesystem parser supervisor passed real-owner/browser and packaging gates and merged at 2e7fbb8. A3 reference workflow acceptance is next. Security and release acceptance continue independently.

Bibliomatics verifies technical publications as code. Start with a small public example; no rendering pipeline is required for your first check.

## Getting started

| Your goal | Start here |
| --- | --- |
| Install and understand requirements | [Installation and compatibility](installation.md) |
| Run your first check | [Quickstart](quickstart.md) |
| Inspect recorded evidence without rendering | [Inspection quickstart](inspection-quickstart.md) |
| Explore the visual workbench | [Studio](studio.md) and [real demonstration captures](demonstrations.md) |
| Try an agent workflow | [First agent workflow](first-agent-workflow.md), [workflow contracts](agent-workflows.md) |
| Adopt an existing manuscript | [Adoption guide](adoption.md) |

## How-to guides

| Task | Guide |
| --- | --- |
| Configure a publication | [Configuration](configuration.md), [policies](policies.md) |
| Verify source examples | [Multi-language tutorial](../examples/multi-language-book/README.md), [language adapters](adapters.md) |
| Declare concepts and prerequisites | [Runnable concept example](../examples/concept-dependencies/README.md), [concepts](concepts.md) |
| Reconcile coverage | [API reference tutorial](../examples/api-reference/README.md), [inventory and coverage](inventory.md) |
| Generate and verify rendered editions | [Public publishing fixture](../examples/acceptance/README.md), [rendering](rendering.md), [print indexing](print-index.md), [PDF verification](pdf-verification.md) |
| Integrate trusted checks in CI | [Evidence](evidence.md), [quality](quality.md), [public fixture](../examples/acceptance/README.md) |
| Configure a local agent client | [MCP clients](mcp-clients.md), [adapter guide](../mcp/README.md) |
| Run restricted Linux parser jobs | [Operator jobs](operator-jobs.md), [Podman setup](podman-operator-setup.md) |
| Investigate a problem | [Troubleshooting](troubleshooting.md) |

## Concepts and architecture

- [Glossary](glossary.md), [architecture views](architecture-views.md) and [implementation architecture](architecture.md).
- [Document model](document-model.md), [parser validation](parser-validation.md) and [shared services](shared-services.md).
- [Security](security.md), [controlled verification](controlled-verification.md), [coordinated parallel execution](parallel-execution.md) and [execution backends](execution-backends.md). Internal two-slot and combined-envelope acceptance is merged; public multi-agent scheduling and whole-host guarantees remain gated.
- [Persistence overview](persistence-overview.md), [contract](persistence-contract.md), [provider evaluation](persistence-providers.md) and [roadmap](persistence-roadmap.md), [offline migration](persistence-migration.md). Local filesystem is the default; [SQLite jobs-only executable](../storage/sqlite/CLI-PREVIEW.md) and [internal PostgreSQL manager](../storage/postgres/README.md) are accepted experimental previews. PostgreSQL launcher and active disconnect recovery are blocked; AWS contracts are not live-service acceptance.

## Reference and status

- [CLI reference](cli.md), [generated command catalog](command-catalog.md), [CLI modernization](cli-roadmap.md), [configuration](configuration.md), [MCP adapter](../mcp/README.md), [MCP interoperability](mcp-interoperability.md).
- [Core acceptance](core-acceptance.md), [A0 acceptance](a0-acceptance.md), [Studio acceptance](studio-acceptance.md), [execution benchmarks](execution-benchmarks.md).
- [Master roadmap](../ROADMAP.md), [agent roadmap](agent-roadmap.md), [reviewed authoring roadmap](authoring-roadmap.md), [Studio roadmap](studio-roadmap.md), [documentation roadmap](documentation-roadmap.md).
- [Release policy](releases.md), [name migration](name-migration.md), [SDK decision](decisions/0001-mcp-sdk.md).
- [Documentation self-verification](self-verification.md) (verified structural coverage).
- [Local Hugo documentation preview](../site/README.md) (verified build; no deployment).
- [Contributing](../CONTRIBUTING.md), [documentation maintenance](documentation.md), [current handoff](../HANDOFF.md).

The core has no third-party Go module dependencies. Use the [installation guide](installation.md) to select the required external tools and review host limits. The toolkit and its read-only previews are pre-release. Automated evidence never grants publication approval. Return to the [project README](../README.md).
