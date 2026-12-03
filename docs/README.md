# Bibliomatics documentation

Bibliomatics verifies technical publications as code. The development executable is `bibliomatics`. Start with an existing example; you do not need to configure a complete rendering pipeline on day one.

## Choose your path

| Your goal | Start here | Continue with |
| --- | --- | --- |
| Try the toolkit | [Quickstart](quickstart.md) | [Inspection quickstart](inspection-quickstart.md) |
| Maintain an existing manuscript | [Adoption guide](adoption.md) | [Configuration](configuration.md), [policies](policies.md) |
| Keep examples and concepts consistent | [Language adapters](adapters.md) | [Concepts](concepts.md), [inventory and coverage](inventory.md) |
| Generate and verify a publication | [Public publishing fixture](../examples/acceptance/README.md) | [Rendering](rendering.md), [print indexing](print-index.md), [PDF verification](pdf-verification.md) |
| Inspect a verification run | [Inspection quickstart](inspection-quickstart.md) | [Evidence](evidence.md), [quality](quality.md), [CLI](cli.md) |
| Understand controlled parser verification | [Controlled verification](controlled-verification.md) | [Agent roadmap](agent-roadmap.md), [security](security.md) |
| Integrate or contribute | [Architecture](architecture.md) | [Shared services](shared-services.md), [contributing](../CONTRIBUTING.md), [documentation maintenance](documentation.md) |

## What you need

The project is pre-release; use a reviewed source revision. The core compiles with Go and has no third-party Go module dependencies. CI uses Go 1.27.4. Docker and a trusted local Asciidoctor image are needed for manuscript checking and parsing. Registered examples require the corresponding language runtime. PDF verification and rendering have separate prerequisites. The existing JSON inspection commands do not invoke any of those external tools.

The published release workflow rehearses Linux, macOS and Windows builds; current cross-compilation is not proof of end-to-end support on every target host. The documented shell walkthroughs use Bash on a POSIX environment. See [releases](releases.md) and [security](security.md).

## Reference and status

- [CLI reference](cli.md): options, examples and exit status.
- [Parser validation](parser-validation.md) and [document model](document-model.md): semantic contract.
- [Troubleshooting](troubleshooting.md): safe recovery from common failures.
- [Roadmap](../ROADMAP.md), [core acceptance](core-acceptance.md), [A0 acceptance](a0-acceptance.md): verified scope.
- [MCP adapter](../mcp/README.md), [MCP roadmap](agent-roadmap.md) and [Studio roadmap](studio-roadmap.md): verified development previews, not released.
- [Architecture decisions](decisions/0001-mcp-sdk.md): official SDK decision.

Return to the [project README](../README.md) for the complete capability list. Automated results never grant publication approval.

For agent integration status and the distinction between stdio tests and official HTTP conformance, see [MCP interoperability](mcp-interoperability.md).

[Configure an MCP client](mcp-clients.md) for the development-preview stdio adapter.

[Studio development preview](studio.md): local browser inspection of a sealed run.

[Studio acceptance record](studio-acceptance.md): browser verification, performance scope and outstanding gates.

[Controlled verification](controlled-verification.md): verified internal Linux parser execution, durable job state, receipt scope and conservative recovery. [Operator jobs](operator-jobs.md) documents the verified Linux CLI preview. [Coordinated parallel execution](parallel-execution.md) defines the upcoming shared owner and worker-pool acceptance gates.

[Execution backends](execution-backends.md): accepted Docker and rootless Podman foreground profiles; [Podman operator setup](podman-operator-setup.md) and [execution benchmarks](execution-benchmarks.md). [Name migration](name-migration.md): merged pre-release transition to Bibliomatics.

[Pluggable durable persistence](persistence-roadmap.md): active state, artifact and scratch extraction roadmap, adapter conformance and ownership guarantees.

[Persistence contract](persistence-contract.md) records the accepted filesystem boundaries; [provider evaluation](persistence-providers.md) documents the proposed SQLite, PostgreSQL, DynamoDB, S3 and offline migration paths.
