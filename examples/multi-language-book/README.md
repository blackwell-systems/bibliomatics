# One publication, three programming languages

A small AsciiDoc manuscript includes tagged sources from Go, Python and JavaScript. Each registered program prints the same expected output. The source is the listing's authoritative input, not a separately copied code block.

Prepare the [quickstart](../../docs/quickstart.md) CLI and parser image. Install Go 1.27 (CI reference 1.27.4), Python 3, Node.js and jq. Python and Node versions are printed but deliberately not pinned in this introductory fixture; pin runtime versions in a reproducible consumer workflow.

```bash
bash examples/multi-language-book/verify.sh
```

The script runs all three examples under the strict profile and expects no blocking findings. It then changes the expected output in a disposable copy and requires three actual golden-output failures. The checked-in manuscript and sources are unchanged.

The programs are trusted local commands, not sandboxed workloads. See [language adapters](../../docs/adapters.md) for version checks, timeouts and other runtimes.
