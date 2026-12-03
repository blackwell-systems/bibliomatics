# Go migration decision

The native Go implementation replaces the Python prototype. No Python implementation, forwarding scripts, duplicate assets or Python CI remain in the candidate tree. The prototype remains recoverable in Git history as a development reference, not as a runtime dependency.

Ruby remains only at the Asciidoctor integration boundary. All runtime assets are embedded. Python remains a supported external language for runnable examples, just like Rust, Node and Go.

The native replacement includes document checks, policies and typed configuration, language adapters, parser-authoritative manuscript verification, editorial registries, concept graphs, API inventory reconciliation, dependency discovery, indexes, quality reports, render caching, PDF comparison and isolated Docker audits. The port does not imply full parser semantics, full legacy migration, approved visuals, or a stable release. Native CI and self-contained public integration fixtures must pass before release.
