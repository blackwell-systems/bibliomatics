# Configuration and supported checks

Run from a trusted book checkout: PYTHONPATH=/path/to/toolkit python3 -m technical_book_toolkit.bookcheck --root . --run-examples

The JSON config (bookcheck.json) names manuscript entry files, root-relative include path attributes, registries, prose rules, and listing limits. The validator recursively follows simple AsciiDoc includes. Use one canonical entry for global IDs and prerequisite ordering. For separate preview entries, run the checker with a separate config; do not list the same manuscript twice.

Example config:

    {
      "entries": ["book/book.adoc"],
      "attributes": {"codedir": "examples"},
      "concepts": "metadata/concepts.json",
      "claims": "metadata/claims.json",
      "findings": "metadata/findings.json",
      "examples": "metadata/examples.json",
      "listing": {"lines": 30, "columns": 72},
      "prose": {"no_em_dash": true, "forbidden": ["seamless"]},
      "global_prefixes": ["book/style/"],
      "global_dependencies": ["bookcheck.json"]
    }

Concept registry: object keyed by concept ID, with defined_at (explicit manuscript anchor) and requires (array of prerequisite IDs). Put a comment such as // defines: concept-id immediately after the definition anchor, or after the heading associated with that anchor. Use // requires: concept-id in passages depending on it. Checks cover explicit declarations, not automatic natural-language understanding.

Claims registry: array of objects with id, section, claim, evidence, status (pending or verified), and verified_against when verified. Evidence may be a URL or a reference to recorded tests; the tool validates presence, not truth.

Findings registry: array with id, section, description, severity (must-fix, should-fix, note), status (open, resolved, accepted), and resolution for resolved or accepted entries.

Examples registry: array with id, sources (root-relative paths), command (argv array, no shell), optional cwd, timeout (seconds), stdout (golden path), exit (expected code, default 0). Commands run only when --run-examples is supplied. Run only trusted manifests in a controlled environment without secrets. The tool is not a sandbox.

--release requires explicit definition markers, verified registered claims, resolved or accepted substantive findings and example execution. Consumers must additionally enforce coverage, rendering, security and editorial review.

--changed PATH ... reports affected configured manuscript entry points based on recursively resolved includes and images, or all entries for configured global changes. It does not run a renderer or prove cache validity. Example dependencies beyond listed includes, external styles and generated assets need explicit integration.

## Scope and limitations

This is a deliberately narrow AsciiDoc scanner, not an Asciidoctor implementation. It supports explicit [#id] and [[id]] anchors, internal <<id>> and simple xref:id[] references, block comments, literal/listing blocks and single tag= includes. Conditional includes, multi-tag or line-range listings, dynamic attributes, inline images, arbitrary macros and full document AST semantics are not implemented. Use the real Asciidoctor build as an additional mandatory gate; extend or replace the scanner with an AST adapter as the manuscript grows.

Prose checks are heuristics and skip inline code, URLs and literal blocks; they do not validate grammar or infer concepts. Listing dimensions are source-space heuristics, not typography measurements. Figure alt-text presence does not certify quality. Review findings, claim evidence and coverage still require editorial and technical judgment. Visual regression and full publishing orchestration are not implemented in this version.
