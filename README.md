<p align="center">
  <a href="https://github.com/blackwell-systems/bibliomatics/actions/workflows/release.yml"><img src="https://img.shields.io/github/actions/workflow/status/blackwell-systems/bibliomatics/release.yml?branch=main&label=release%20rehearsal&style=for-the-badge" alt="Release rehearsal"></a>
  <a href="go.mod"><img src="https://img.shields.io/badge/core-Go_standard_library-00ADD8?style=for-the-badge&logo=go&logoColor=white" alt="Go standard library"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-Apache_2.0-333?style=for-the-badge" alt="License"></a>
  <a href="CHANGELOG.md"><img src="https://img.shields.io/badge/status-pre--release-6b7280?style=for-the-badge" alt="Status: pre-release"></a>
</p>

<h1 align="center">
  <img src="assets/branding/bibliomatics.png" alt="Bibliomatics" width="780">
</h1>

**Build technical publications with the same engineering discipline as software.**

Bibliomatics is an open-source publication engineering toolkit for authors, engineering teams, CI pipelines, and AI agents. It treats a technical publication as a structured, versioned artifact and verifies it the way CI verifies code: it parses the manuscript, checks structure and cross-references, runs the code examples against their expected output, reconciles API coverage, checks rendered PDFs and printed indexes, and seals the results in a receipt tied to exact inputs. Authors, CI and AI agents read the same evidence through the CLI, a local browser workbench (Studio) or an optional read-only MCP adapter.

It runs on your machine with no database, cloud account or custom manuscript repository, and it keeps your editor, Git workflow and renderer. The core is a single Go binary with no third-party module dependencies. AsciiDoc is the implemented manuscript format.

It grew out of writing technical books and is used on a Go standard library reference of roughly 1,500 to 2,000 pages. As of December 2026 that manuscript tracks 122 executable examples, 739 technical claims and 303 drafted API coverage rows. [Treating a Technical Book Like a Software System](https://blog.blackwell-systems.com/posts/bibliomatics-publication-engineering/) tells the story and explains the design decisions.

[Quickstart](#quickstart) · [Adopt an existing book](#adopt-an-existing-book) · [Documentation](docs/README.md) · [Roadmap](ROADMAP.md)

## What it answers

| Question | Command |
| --- | --- |
| Is my Docker and parser setup usable? | `doctor` |
| Do includes, anchors and cross-references resolve? | `check` |
| Which cross-references point at sections I have not written yet? | `references` |
| Which technical claims still need verification? | `check --release` with a claims registry |
| Do my code examples still run and match their recorded output? | `check --run-examples` |
| What does the parsed manuscript actually contain? | `parse`, `document` |
| Are concepts introduced before they are needed? | `concepts` |
| Which APIs have I covered, and which are missing or excluded? | `inventory`, `coverage` |
| Which entries does a changed file affect? | `dependencies` |
| Can I generate the glossary and subject and API indexes? | `index` |
| Are PDF pages, fonts, destinations and printed index page numbers correct? | `pdf-verify` |
| Do editions or rebuilds differ in content or pixels? | `pdf-compare`, `visual` |
| What was verified, for which inputs and toolchain, and is it still current? | `evidence run`, `evidence verify`, `quality` |
| Can I browse or query all of that? | `serve` (Studio), `inspect` |

Every command has `--help`. `bibliomatics commands` emits a machine-readable catalog. See the [CLI reference](docs/reference/cli.md).

## Requirements

| Capability | Needs |
| --- | --- |
| Build the CLI | Go 1.27.4 (the CI reference toolchain) and Git |
| Manuscript checks | Docker, or a compatible engine such as Colima, plus a local Asciidoctor image (built below) |
| Example execution | The runtimes your examples use (Go, Python, Node.js, Rust and others) |
| PDF checks | Poppler; qpdf for internal-link checks |
| Rendering | Your own renderer; Bibliomatics checks its output and does not replace it |
| Studio | A browser and a sealed verification run |

Linux is the reference host. macOS works with a local Docker engine, but Docker must be able to see the parser's scratch directory (see [known limits](#known-limits)). See [installation](docs/getting-started/installation.md) for platform details.

## Quickstart

Build from a clean checkout. The project is pre-release, so pin an exact commit when you adopt it.

```bash
git clone https://github.com/blackwell-systems/bibliomatics.git
cd bibliomatics
mkdir -p build
CGO_ENABLED=0 go build -trimpath -buildvcs=true -o build/bibliomatics ./cmd/bibliomatics
```

**1. Check the host.** `doctor` reports Docker CLI, engine, context and credential-helper problems before they turn into confusing parser failures.

```bash
./build/bibliomatics doctor
```

**2. Build the parser image.**

```bash
docker build -t booktool-parser:local - <<'DOCKERFILE'
FROM ruby:3.3-slim
RUN gem install asciidoctor -v 2.0.23 --no-document
DOCKERFILE
./build/bibliomatics doctor --parser-image booktool-parser:local
```

The second `doctor` run also probes whether Docker can see the parser's scratch directory.

**3. Verify the sample book.** The [minimal technical book](examples/quickstart/) has a manuscript, a tagged Go listing, golden output and editorial registries.

```bash
./build/bibliomatics check \
  --root examples/quickstart \
  --run-examples --release \
  --report build/quickstart/diagnostics.json
```

This follows includes, verifies cross-references and concept declarations, runs the example and compares its output. It exits nonzero on blocking findings.

**4. Summarize the results.**

```bash
./build/bibliomatics quality \
  --build-dir build/quickstart \
  --json build/quickstart/quality.json \
  --html build/quickstart/quality.html
```

Open `build/quickstart/quality.html`. Stages without a supplied report show as `not-run`, never as passed.

**5. Open Studio.**

```bash
bash examples/quickstart/studio.sh
```

The script needs a clean checkout. It seals a fresh verification run, verifies its receipt and starts Studio on a loopback port. Open the private URL it prints; stop it with Ctrl+C. See the [Studio guide](docs/guides/studio.md) for reusing an existing run.

Next: [the full quickstart](docs/getting-started/quickstart.md) adds real parsing, generated indexes and a deliberate failure. The [public publishing example](examples/acceptance/README.md) shows a complete multi-chapter pipeline with light and dark PDFs and numeric print indexes. The quickstart and that example both run in CI.

## Adopt an existing book

Bibliomatics works beside your current tools, so you can adopt it one stage at a time.

1. **Pin it.** Record the toolkit commit, for example in a lock file, and build the binary from that commit with the flags above. Pin the parser image and example toolchains too.
2. **Wrap it.** Call the binary from your own Makefile or scripts, so the routine path is one command for authors and CI. On macOS, set `BIBLIOMATICS_PARSER_TMPDIR` to a directory under your home or project.
3. **Start with structure.** Copy the [sample configuration](examples/quickstart/bookcheck.json) and run `check`. For an existing book, start from a reviewed baseline of current findings instead of disabling rules.
4. **Add examples.** Link printed listings to tagged source files and enable `check --run-examples`.
5. **Add knowledge.** Declare concept prerequisites, reconcile API coverage and record claims and review findings, as far as your book needs them.
6. **Seal and render.** Record a trusted verification plan, seal runs into receipts, and add PDF and print-index checks for the editions you build.

See the [adoption guide](docs/getting-started/adoption.md), [configuration reference](docs/reference/configuration.md) and [troubleshooting](docs/getting-started/troubleshooting.md).

## What a passing result means

- A passing check is evidence about the inputs supplied and the rules implemented. It is not proof of factual accuracy, complete API coverage, accessibility or approved layout.
- Checks that did not run are reported as `not-run`. Missing evidence never becomes a pass.
- A receipt records exact inputs and toolchain identity. If any of them changes, the receipt is stale until you verify again.
- Bibliomatics cannot judge whether an explanation is clear, whether a definition helps a beginner, or whether an example covers the failures readers actually hit. Those still need human review.
- Publication approval stays with the author and editor. Bibliomatics has no approval API.
- Example and renderer commands execute trusted code. Do not use Bibliomatics as a sandbox for untrusted projects.

## Interfaces

- **CLI:** the primary interface, for people, CI and agents with shell access. Agents can use `bibliomatics commands` to discover operations and `bibliomatics inspect --envelope` to get structured evidence. See [agent workflows](docs/guides/agent-workflows.md).
- **Studio:** a local, read-only browser workbench covering sections, search, concept relationships, coverage, diagnostics, readiness and receipt-bound page previews. It never reruns verification or serves arbitrary files. See the [Studio guide](docs/guides/studio.md).
- **MCP:** an optional adapter, built separately, that gives MCP clients bounded read-only inspection of one configured workspace. It cannot edit, run jobs or approve anything. See the [MCP adapter](mcp/README.md).

All three use the same shared inspection services and report the same evidence.

## Known limits

- **Format:** AsciiDoc is the only implemented manuscript format.
- **Docker scratch mounts:** parsing needs Docker. If Docker cannot see the default temporary directory, which is common on macOS, set `BIBLIOMATICS_PARSER_TMPDIR`; `doctor --parser-image` detects this.
- **Strict PDF preflight:** `pdf-verify` refuses a PDF when Poppler reports diagnostics. Renderers that name destinations after a long preview URL can exceed the PDF name limit of 127 bytes; set `tolerate_long_names` in the manifest to accept exactly that warning, or keep anchors and preview paths short.
- **Fit:** the payoff grows with length and revision churn. For a short piece, the cost of stable identifiers, registries and executable examples may outweigh the benefit.
- **Optional tools:** individual PDF checks need their tools installed, for example qpdf for internal links.
- **Linux-only operator features:** controlled parser jobs, and the optional persistence providers they use, are experimental and Linux-only. Normal verification does not need them.

## Project status

**Pre-release.** No stable release has been published.

| Tier | Includes |
| --- | --- |
| Accepted core | Native CLI, semantic checks, example execution, concepts, coverage, indexes, PDF checks, receipts and quality reports; CI-verified on public fixtures |
| Previews | Studio and the read-only MCP adapter |
| Experimental | Controlled Linux parser jobs, durable job persistence (SQLite, PostgreSQL, AWS) and internal evidence-bound authoring; not needed for normal use |

See the [roadmap](ROADMAP.md) for exact scope and outstanding gates, the [release policy](docs/reference/releases.md) and the [security boundaries](docs/architecture/security.md).

## Documentation

| Start here | Purpose |
| --- | --- |
| [Documentation home](docs/README.md) | All guides, by task |
| [Quickstart](docs/getting-started/quickstart.md) and [adoption](docs/getting-started/adoption.md) | First verified book, then your own |
| [CLI](docs/reference/cli.md) and [configuration](docs/reference/configuration.md) | Commands, registries, policies, inputs and outputs |
| [Evidence](docs/concepts/evidence.md) and [quality reports](docs/guides/quality.md) | Receipts, freshness and summaries |
| [PDF verification](docs/guides/pdf-verification.md) and [print indexes](docs/guides/print-index.md) | Rendered-output checks |
| [Publication engineering](docs/concepts/publication-engineering.md) | Why the toolkit exists, its principles and architecture |
| [Treating a Technical Book Like a Software System](https://blog.blackwell-systems.com/posts/bibliomatics-publication-engineering/) | The story behind the toolkit, from the books that shaped it |

Contributors: [CONTRIBUTING](CONTRIBUTING.md), [architecture](docs/architecture/README.md), [handoff](HANDOFF.md), [changelog](CHANGELOG.md).

## License

[Apache License, Version 2.0](LICENSE). Public examples and tests use self-contained synthetic manuscripts.
