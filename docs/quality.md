# Quality reporting and indexes

booktool index consumes the shared document model, a concept registry with optional term/definition, explicit subject index entries (term and anchors), and optional API coverage rows. It emits sorted JSON and an optional AsciiDoc appendix fragment using stable cross-references. It rejects invalid anchors and duplicate entries. A concept may be used for prerequisites without becoming a glossary entry. Authors explicitly curate index terms: no automatic extraction of every term or implicit inference of definitions is claimed. API rows are indexed at their declared anchors, including drafts; excluded rows are omitted. The fragment is a build artifact, not an automatically edited manuscript. Page-number indexes and inline AsciiDoc index-term extraction are future work. The initial AsciiDoc generator accepts plain text (no newlines or plus delimiters).

booktool quality reads named JSON reports in a build directory and writes a standalone HTML and JSON summary. Absent reports are marked not-run, coverage gaps incomplete, and smoke visual comparisons never count as approved baseline comparisons. This is informational, not a gate or a release certificate. Use a fresh build directory or delete stale reports before a run; artifact freshness is the caller's responsibility. Existing individual checks remain authoritative. Reports may contain private manuscript diagnostics; do not publish them publicly without permission.

Example:
    booktool index --input build/document.json --concepts metadata/concepts.json --subjects metadata/subjects.json --coverage metadata/coverage.json --json build/indexes.json --adoc build/indexes.adoc
    booktool quality --build-dir build --json build/quality.json --html build/quality.html
