# Quickstart: inspect a verified book without rendering a PDF

This example uses the same small book as the [first quickstart](quickstart.md). It creates a sealed verification run and queries it through the shared service. It does not require Vivliostyle, Poppler, qpdf or a PDF renderer. MCP and Studio are not needed. The [optional MCP adapter](../../mcp/README.md) and [Studio](../studio.md) are verified read-only previews; both can inspect recorded evidence without silently running the plan.

## 1. Prepare the existing example

From the repository root, follow steps 1–2 of the [quickstart](quickstart.md): build `build/bibliomatics` and create the local `booktool-parser:local` Docker image. Use Bash, Go 1.27.4 (CI toolchain) and Docker. Review the [verification plan](../../examples/quickstart/verification.json) and [script](../../examples/quickstart/verify.sh) before running them. They execute only the trusted fixture's declared Go example and parser commands.

## 2. Capture identity and run the plan

```bash
{
  go version
  docker image inspect --format '{{.Id}}' booktool-parser:local
} > build/quickstart-toolchain.txt

build/bibliomatics evidence run --root . \
  --plan examples/quickstart/verification.json \
  --run-dir build/inspection-demo
```

The run directory must not exist. On a later run use a new directory name and update the inspection commands accordingly. The plan hashes the example directory, binary and measured identity file; its script checks that the Go version and image ID match before and after verification. This is a small declared-input example, not comprehensive external toolchain capture. Re-measure identity before later freshness checks. Use the reproducible build flags in the first quickstart when rebuilding in a different clean checkout; consult [binary identity](../concepts/evidence.md#binary-identity-across-checkouts). Existing matching sealed runs can be inspected directly without rerunning the plan.

## 3. Query the recorded results

```bash
build/bibliomatics inspect --plan examples/quickstart/verification.json \
  --run-dir build/inspection-demo --edition quickstart --operation overview

build/bibliomatics inspect --plan examples/quickstart/verification.json \
  --run-dir build/inspection-demo --operation sections

build/bibliomatics inspect --plan examples/quickstart/verification.json \
  --run-dir build/inspection-demo --operation search --query greeting

build/bibliomatics inspect --plan examples/quickstart/verification.json \
  --run-dir build/inspection-demo --operation dependency-impact --filter hello.go

build/bibliomatics inspect --plan examples/quickstart/verification.json \
  --run-dir build/inspection-demo --operation readiness
```

Expect a current receipt, a Greeting section, matching recorded text, and `book.adoc` as an affected entry. Readiness must still require manual review; the example does not render PDFs or record full release coverage. Use `--envelope` for the common versioned response. These inspection calls do not execute the plan.

## 4. See why freshness matters

Append a line to the disposable output report (not the checked-in manuscript):

```bash
printf '\n' >> build/inspection-demo/artifacts/diagnostics.json
build/bibliomatics inspect --plan examples/quickstart/verification.json \
  --run-dir build/inspection-demo --operation sections
```

Expect exit 1, stale evidence and no section rows. Do not repair a receipt or write the old artifact back to make it pass; run the reviewed plan in a fresh directory.

Continue with [evidence](../evidence.md), [CLI reference](../cli.md) and the [complete publishing example](../../examples/acceptance/README.md).
