# Public publishing acceptance fixture (C1)

Working with Errors is a small, independent two-chapter technical publication. It exercises the toolkit's real parser, tagged Go example, concept graph, compiler inventory, explicit coverage plan, generated indexes, paged-media HTML and PDF checks. It is a test fixture, not a comprehensive reference for the errors package.

The three authored API dispositions are deliberately drafted, not approved. The script verifies the release coverage gate rejects the incomplete plan. Visual repeat-build comparison is a smoke test, never a reviewed baseline. No review fingerprints or approvals are generated automatically.

## Run

Use Go 1.27.4, Ruby with Asciidoctor 2.0.23, Docker, Node 22.16.0, Poppler, qpdf, jq and DejaVu fonts. Build the parser image as described in the quickstart. Install the committed Vivliostyle CLI dependency tree with npm ci in this directory. CI uses Chrome 143.0.7499.192 and a digest-pinned Ruby base image. The acceptance workflow records actual tool versions; runner OS packages and fonts are not yet digest-pinned.

From the repository root:

```sh
CGO_ENABLED=0 go build -trimpath -buildvcs=true -o build/bibliomatics ./cmd/bibliomatics
mkdir -p build
cd examples/acceptance && npm ci && cd ../..
bash examples/acceptance/identify.sh build/bibliomatics examples/acceptance/node_modules/.bin/vivliostyle > build/acceptance-toolchain.txt
build/bibliomatics evidence run --root . --plan examples/acceptance/evidence-plan.json --run-dir build/acceptance
build/bibliomatics evidence verify --root . --plan examples/acceptance/evidence-plan.json --run-dir build/acceptance
build/bibliomatics quality --evidence-plan examples/acceptance/evidence-plan.json --evidence-run build/acceptance --json build/bound-quality.json --html build/bound-quality.html
```

The run directory must not exist. Outputs are created in its artifacts subdirectory, and the evidence receipt records the declared source inputs, plan, command, measured toolchain file and all generated artifacts. The environment measurement includes tool versions, executable hashes, font files and the parser image ID; the same measurement is repeated at the end of the run. Re-measure the identity file before a later freshness check on a changed environment. The browser selection and npm lock are recorded, not every installed browser or shared-library byte. See [evidence integrity](../../docs/evidence.md). The script renders light, dark and an independent light repeat in distinct directories, derives index entries from converter sidecars and actual named destinations, and checks printed labels, links, fonts, edition consistency and repeat-build byte equality. The renderer writes `book.raw.pdf`. An explicit publication-finalization stage sets the Info creation and modification dates from `SOURCE_DATE_EPOCH` and writes `book.pdf` with qpdf deterministic IDs. It checks that finalization preserves extracted page content, destinations and raster appearance. Raw PDFs and their repeat-comparison report are retained. The final PDFs must pass the unmodified strict byte comparator; a raw-render mismatch is not reported as raw reproducibility. See the [qpdf JSON update contract](https://qpdf.readthedocs.io/en/latest/json.html). It also verifies a wrong print-index numbering contract fails. The fixture uses single-line, single-column decimal index rows, and the generated reference indexes are appended only in the render copy.

The renderer integration passed [the public acceptance run](https://github.com/blackwell-systems/bibliomatics/actions/runs/47018273313), including strict final-byte reproducibility. Download its public-publishing-acceptance artifact for the actual PDFs, raw renders, indexes and reports. The actual PDFs need maintainer review; successful machine checks do not grant release approval.

For a faster introduction without the renderer or PDF utilities, use the [inspection quickstart](../../docs/inspection-quickstart.md). The publishing fixture also exercises the full shared inspection operations and envelope against real sealed artifacts in CI.
