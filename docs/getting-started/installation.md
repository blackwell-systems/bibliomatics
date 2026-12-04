# Installation and compatibility

Bibliomatics is pre-release. Build a reviewed, immutable source revision; no stable release has been published. The root Go module declares Go 1.23, while the integrated reference toolchain is Go 1.27.4. Selected controlled-operation tests run on Go 1.23.12; that is not an established minimum for every command, external toolchain or optional module.

## Build the native CLI

From a trusted checkout, using Bash:

```bash
git clone https://github.com/blackwell-systems/bibliomatics.git
cd bibliomatics
git rev-parse HEAD
mkdir -p build
go build -o build/bibliomatics ./cmd/bibliomatics
./build/bibliomatics --help
```

Record the resolved commit; pin it for repeatable adoption. The core uses only the Go standard library. Optional MCP and storage modules have independent dependency and toolchain requirements. See [release rehearsal](../releases.md).

## Install only what your workflow needs

| Capability | Requirements and limits |
| --- | --- |
| Native core build | Go 1.27.4 reference toolchain; Git for source checkout |
| Inspect existing evidence | Native binary and sealed run with recorded artifacts; no parser/renderer invocation |
| Ordinary AsciiDoc manuscript checks | Docker and trusted local Asciidoctor image, as in [quickstart](quickstart.md); optional direct Ruby extraction uses Asciidoctor 2.0.23 |
| Execute examples | Reviewed registry and corresponding runtime/version (Go for quickstart); see [adapters](../adapters.md) |
| Render publication | Consumer-selected trusted renderer and dependencies; see [rendering](../rendering.md) |
| Verify PDF | Installed tools for selected checks, including Poppler and qpdf where needed; see [PDF verification](../pdf-verification.md) |
| Studio | Native binary, compatible browser, recorded evidence; local read-only preview |
| MCP | Separately built optional adapter, explicit workspace binding and compatible client; see [MCP clients](../mcp-clients.md) |
| Controlled Docker jobs | Supported Linux host, local Docker daemon and reviewed image; see [operator jobs](../operator-jobs.md) |
| Controlled Podman jobs | Supported rootless Linux, reviewed systemd/cgroup/storage profile and explicit preflight; see [Podman setup](../podman-operator-setup.md) |
| Persistence | Default private local filesystem; separate experimental SQLite Linux/CGO executable; separate experimental PostgreSQL jobs-only executable; AWS contracts only |

## Platform scope

| Platform | Current guidance |
| --- | --- |
| Linux | Reference integration host; use the capability-specific setup |
| macOS | Native builds rehearsed; ordinary Docker-based workflows require a working local Docker environment; controlled Linux host profiles are not native macOS features |
| Windows | Native builds rehearsed; use PowerShell-compatible paths and executable suffix when adapting commands; Bash walkthroughs are not native PowerShell scripts |
| WSL | Bash workflows can be attempted with a supported Go toolchain and working Docker integration; WSL is not independently certified for controlled Linux/rootless profiles. Verify the actual kernel, mount, cgroup and systemd conditions before relying on those profiles. |

Cross-compilation is not evidence of end-to-end host compatibility. Do not assume an optional adapter or controlled runtime works solely because the core binary builds.

Next: [first verification](quickstart.md), [read-only inspection](inspection-quickstart.md), [troubleshooting](troubleshooting.md).

An optional [SQLite-enabled jobs-only operator](../../storage/sqlite/CLI-PREVIEW.md) can be built separately on reviewed Linux/CGO for the experimental dedicated ext4 Docker profile. It is not the default CLI or a supported distributed release.

The [PostgreSQL jobs-only executable](../../storage/postgres/CLI-PREVIEW.md) is separately built on reviewed Linux and accepted experimentally. Do not deploy as a supported production operator. The default binary remains independent of database drivers. See [persistence roadmap](../persistence-roadmap.md) for acceptance status.
