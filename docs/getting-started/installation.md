# Installation and compatibility

Bibliomatics is pre-release. Build a reviewed, immutable source revision; no stable release has been published. The root Go module declares Go 1.23, while the integrated reference toolchain is Go 1.27.4. Selected controlled-operation tests run on Go 1.23.12; that is not an established minimum for every command, external toolchain or optional module.

## Build the native CLI

From a trusted checkout, using Bash:

```bash
git clone https://github.com/blackwell-systems/bibliomatics.git
cd bibliomatics
git rev-parse HEAD
mkdir -p build
CGO_ENABLED=0 go build -trimpath -buildvcs=true -o build/bibliomatics ./cmd/bibliomatics
./build/bibliomatics --help
```

For evidence-bound use, build from a clean Git checkout of the exact revision with the same Go toolchain, target, build flags and effective build environment. `-trimpath` removes checkout paths; `CGO_ENABLED=0` selects the native static core build; `-buildvcs=true` retains revision/time/dirty metadata (do not strip provenance to make hashes match). A different dirty state, revision, toolchain, target, build setting or measured dependency may legitimately change the binary or receipt. Rebuilding this way does not establish cross-platform reproducibility or guarantee that a receipt with other changed inputs remains current.

Record the resolved commit; pin it for repeatable adoption. The core uses only the Go standard library. Optional MCP and storage modules have independent dependency and toolchain requirements. See [release rehearsal](../releases.md).

## Install only what your workflow needs

No database, job manager, remote provider or cloud account is needed for ordinary verification and inspection. Start with the core binary; add only the parser, example runtimes or PDF tools required by your publication.

| Capability | Requirements and limits |
| --- | --- |
| Native core build | Go 1.27.4 reference toolchain; Git for source checkout |
| Inspect existing evidence | Native binary and sealed run with recorded artifacts; no parser/renderer invocation |
| Ordinary AsciiDoc manuscript checks | Docker and trusted local Asciidoctor image, as in [quickstart](quickstart.md); optional direct Ruby extraction uses Asciidoctor 2.0.23 |
| Execute examples | Reviewed registry and corresponding runtime/version (Go for quickstart); see [adapters](../adapters.md) |
| Render publication | Consumer-selected trusted renderer and dependencies, run unchanged by `render-cache`; see [rendering](../guides/rendering.md) |
| Rendering previews (`appearances`, `units`) | Opt-in. A Vivliostyle installation you install yourself (CLI 11.6.1, Viewer and Core 2.47.2) and Poppler. The default `appearances` path also needs Node and a Chromium browser. The renderer driver (`renderer.driver: "driver"` in `appearances`, and `units render`) loads that viewer unmodified in Chrome for Testing (152.0.7977.75 or 159.0.8154.112, the builds it is proved on) and does not run Node to render; `units render` also needs qpdf. Bibliomatics does not bundle Vivliostyle. See [renderer maintenance](../guides/renderer-maintenance.md) |
| Verify PDF | Installed tools for selected checks, including Poppler and qpdf where needed; see [PDF verification](../pdf-verification.md) |
| Studio | Native binary, compatible browser, recorded evidence; read-only inspection preview by default |
| MCP | Separately built optional adapter, explicit workspace binding and compatible client; see [MCP clients](../mcp-clients.md) |


## Platform scope

| Platform | Current guidance |
| --- | --- |
| Linux | Reference integration host; use the capability-specific setup |
| macOS | Native builds rehearsed; ordinary Docker-based workflows require a working local Docker environment; controlled Linux host profiles are not native macOS features |
| Windows | Native builds rehearsed; use PowerShell-compatible paths and executable suffix when adapting commands; Bash walkthroughs are not native PowerShell scripts |
| WSL | Bash workflows can be attempted with a supported Go toolchain and working Docker integration; WSL is not independently certified for controlled Linux/rootless profiles. Verify the actual kernel, mount, cgroup and systemd conditions before relying on those profiles. |

Cross-compilation is not evidence of end-to-end host compatibility. Do not assume an optional adapter or controlled runtime works solely because the core binary builds.

Next: [first verification](quickstart.md), [read-only inspection](inspection-quickstart.md), [troubleshooting](troubleshooting.md).

## Advanced operator previews (not required)

For restricted Linux Docker/Podman parser jobs, experimental SQLite/PostgreSQL/AWS jobs-only binaries and provider-specific deployment requirements, see [advanced operator previews](../guides/README.md#advanced-operator-previews). The default binary remains independent of database drivers. These are not production distribution claims.
