# Public publishing acceptance fixture (C1)

Working with Errors is a small, independent two-chapter technical publication. It exercises the toolkit's real parser, tagged Go example, concept graph, compiler inventory, explicit coverage plan, generated indexes, paged-media HTML and PDF checks. It is a test fixture, not a comprehensive reference for the errors package.

The three authored API dispositions are deliberately drafted, not approved. The script verifies the release coverage gate rejects the incomplete plan. Visual repeat-build comparison is a smoke test, never a reviewed baseline. No review fingerprints or approvals are generated automatically.

## Run

Use Go 1.27, Ruby with Asciidoctor 2.0.23, Docker, Node 22, Poppler, qpdf, jq and DejaVu fonts. Build the parser image as described in the quickstart. Install the pinned top-level Vivliostyle CLI dependency with npm install in this directory (lockfile and browser full-version pin are outstanding). The acceptance workflow records the resolved package lock and tool versions; this does not establish a fully locked environment yet.

From the repository root:

```sh
go build -o build/booktool ./cmd/booktool
mkdir -p build
cd examples/acceptance && npm install && cd ../..
bash examples/acceptance/run.sh build/booktool build/acceptance examples/acceptance/node_modules/.bin/vivliostyle
```

The output directory must not exist. The script renders light, dark and an independent light repeat in distinct directories, derives index entries from converter sidecars and actual named destinations, and checks printed labels, links, fonts, edition consistency and repeat-build byte equality. It retains failure evidence and fails on nonidentity, rather than normalizing away a mismatch. It also verifies a wrong print-index numbering contract fails. The fixture uses single-line, single-column decimal index rows, and the generated reference indexes are appended only in the render copy.

The renderer integration is a candidate until CI artifacts demonstrate success. The actual PDFs need maintainer review; successful machine checks do not grant release approval.
