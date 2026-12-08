# Quickstart: verify a small technical book

This walkthrough uses the synthetic [example book](../../examples/quickstart/) checked into this repository. Use the CI reference Go 1.27.4 toolchain and Docker for manuscript verification. See [installation and compatibility](installation.md) for the distinction between the module version and verified host capabilities. The optional direct Ruby extraction path requires Ruby with Asciidoctor 2.0.23. Run commands from the toolkit repository root.

## 1. Build the toolkit

```bash
mkdir -p build
CGO_ENABLED=0 go build -trimpath -buildvcs=true -o build/bibliomatics ./cmd/bibliomatics
```

For evidence-bound use, build from a clean Git checkout of the exact revision with the same Go toolchain, target, build flags and effective build environment. `-trimpath` removes checkout paths; `CGO_ENABLED=0` selects the native static core build; `-buildvcs=true` retains revision/time/dirty metadata (do not strip provenance to make hashes match). A different dirty state, revision, toolchain, target, build setting or measured dependency may legitimately change the binary or receipt. Rebuilding this way does not establish cross-platform reproducibility or guarantee that a receipt with other changed inputs remains current.

If Docker configuration is uncertain, run `bibliomatics doctor` before preparing the image. Use `bibliomatics doctor --parser-image booktool-parser:local` after the image is available to check the effective scratch mount. See the [CLI diagnosis guide](../reference/cli.md#diagnose-the-direct-parser-environment).

Prepare the trusted local parser image configured by the fixture:

```bash
docker build -t booktool-parser:local - <<'DOCKERFILE'
FROM ruby:3.3-slim
RUN gem install asciidoctor -v 2.0.23 --no-document
DOCKERFILE
```

The tag is a local development example, not an immutable production pin.

## 2. Inspect the book

```text
examples/quickstart/
├── book.adoc
├── bookcheck.json
├── hello.go
├── stdout.txt
├── concepts.json
├── claims.json
├── findings.json
├── examples.json
└── subjects.json
```

The manuscript includes a tagged region of the actual Go source, rather than duplicating code in prose. The example registry names the source, runtime, arguments and expected output. The concept registry ties an explicitly declared concept to a manuscript anchor. The claims and findings registries are intentionally empty in this small example.

## 3. Verify the manuscript and run its example

```bash
./build/bibliomatics check --root examples/quickstart \
  --run-examples --release \
  --report build/quickstart/diagnostics.json
```

The command should exit successfully with zero blocking findings. The release flag enables additional implemented editorial checks; it is not a publication approval.

To inspect the source dependencies:

```bash
./build/bibliomatics dependencies --root examples/quickstart --entry book.adoc
```

Expected dependency array: `["book.adoc","hello.go"]`.

## 4. Parse with real Asciidoctor

Install the required Ruby gem if necessary:

```bash
gem install asciidoctor -v 2.0.23 --no-document
```

Extract the bundled resources to a directory that does not already exist. Then generate and validate the document model.

```bash
./build/bibliomatics assets --dir build/quickstart/assets
ruby build/quickstart/assets/asciidoc_ast.rb \
  examples/quickstart book.adoc > build/quickstart/document.json

./build/bibliomatics document --input build/quickstart/document.json \
  --claims examples/quickstart/claims.json \
  --findings examples/quickstart/findings.json \
  --report build/quickstart/document-check.json
```

The checker and document export share the Asciidoctor parser. The document command additionally validates registry anchors, and applies the same claim and finding integrity rules as `check` to `--claims` and `--findings`. Parser output may contain manuscript text, so keep private-book output in appropriately restricted locations.

## 5. Generate indexes

```bash
./build/bibliomatics index --input build/quickstart/document.json \
  --concepts examples/quickstart/concepts.json \
  --subjects examples/quickstart/subjects.json \
  --json build/quickstart/indexes.json \
  --adoc build/quickstart/indexes.adoc
```

The glossary and subject index reference the explicit section anchor. No API coverage file is supplied, so package and API indexes are empty.

## 6. Summarize verification

```bash
./build/bibliomatics quality --build-dir build/quickstart \
  --json build/quickstart/quality.json \
  --html build/quickstart/quality.html
```

Open the HTML file. Manuscript, document structure and index stages should pass; API coverage and both visual-baseline stages remain not-run. The JSON field `release_approved` remains false. The sample does not render a PDF or claim complete release readiness.

## 7. Observe a real failure

Make a disposable copy so the checked-in fixture stays intact:

```bash
cp -R examples/quickstart build/quickstart/broken-book
printf 'incorrect output\n' > build/quickstart/broken-book/stdout.txt

./build/bibliomatics check --root build/quickstart/broken-book \
  --run-examples --report build/quickstart/failure.json
```

Expect exit status 1 and a blocking `example-execution` finding containing `stdout differs from golden`. Integrity and execution failures cannot be waived through an editorial policy or baseline.

## Next

Try the [read-only inspection quickstart](inspection-quickstart.md) to seal this small book into an evidence run and query its sections, text and dependency impact without a renderer.

Use the [configuration guide](../configuration.md) to set up your own book, [CLI reference](../cli.md) for command behavior, and [rendering guide](../rendering.md) to integrate a pinned renderer and reviewed PDF baselines. Work only with trusted checkouts and manifests.
