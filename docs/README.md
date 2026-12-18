# Bibliomatics documentation

Bibliomatics verifies technical publications as code and makes recorded publication evidence understandable to humans and agents. Use your ordinary editor, Git and CI.

| Area | What you will find |
| --- | --- |
| [Getting started](getting-started/README.md) | Installation, first check, inspection and adoption |
| [Guides](guides/README.md) | Practical verification, rendering, authoring and Studio workflows |
| [Reference](reference/README.md) | Commands, configuration, policy and MCP setup |
| [Concepts](concepts/README.md) | Semantic structure, prerequisites, API coverage and evidence |
| [Architecture](architecture/README.md) | Maintainer contracts, safety and implementation decisions |
| [Archive](archive/README.md) | Historical milestones and completed experiments |

## Your first steps

1. [Install the toolkit](getting-started/installation.md).
2. [Run the public quickstart](getting-started/quickstart.md).
3. [Inspect evidence](getting-started/inspection-quickstart.md) or open [Studio](guides/studio.md).
4. [Connect a read-only MCP client](reference/mcp-clients.md) or [adopt your publication](getting-started/adoption.md).

For a large book, [rendering](guides/rendering.md) covers batch render plans and the opt-in previews that render several reading themes from one layout (`appearances`) and re-render only changed parts (`units`). [Renderer maintenance](guides/renderer-maintenance.md) covers supporting new Vivliostyle and Chrome releases, and the [architecture index](architecture/README.md) lists the design notes behind them.

No database, cloud service, proprietary manuscript repository or specialized graph encoding is required. Optional controlled jobs and persistence are experimental and maintenance-only. The project is pre-release; recorded verification is not publication approval.

[Current roadmap](../ROADMAP.md) · [Product scope](architecture/decisions/0002-product-scope.md) · [Project README](../README.md)
