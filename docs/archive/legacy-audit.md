# Local legacy compatibility audit

This optional tool is deliberately separate from CI and consumer publishing. It never clones, fetches, publishes, creates baselines, or runs a manuscript's build commands. It assumes a trusted, **disposable** checkout with its generated assets already prepared using the original pipeline. Do not prepare assets in a production checkout for this audit. Use a locally available trusted Docker image pinned to the consumer's existing parser version (prefer a digest).

Run from the toolkit repository, with the output redirected to a private location outside both repositories:

    bibliomatics audit --root /path/to/disposable-copy --entry book/book.adoc --image YOUR_LOCAL_PARSER_IMAGE --attribute edition=light --attribute imagesdir=. > /private/path/light-audit.json

Repeat for each entry and exact edition attributes. The checkout and extractor are mounted read-only, the container has no network, image pulling is disabled, and no host credentials or Docker socket are mounted. The tool writes only to stdout/stderr. Reports include parser diagnostics that may contain private source information; never publish them or commit them to a public repository. Listing text is not included in the summary.

Exit codes: 0 means the structural audit reported no findings; 1 means findings require review; 2 means execution or parsing failed. The wrapper assumes Docker on a POSIX host. The container must provide Ruby and Asciidoctor. It does not load consumer extensions, verify asset presence or compare rendered output, and a successful audit is not evidence of full legacy compatibility. Compare its findings and anchors against the original parser/render pipeline separately in the disposable checkout before any migration. Keep original release and rendering commands intact.
