# API inventory and coverage

An inventory describes the API declarations a publication has chosen to cover. A coverage plan records editorial dispositions against that inventory; a reconciliation report checks them against the parsed manuscript. The core is independent of programming language and provider.

## Inventory contract

```json
{
  "schema_version": 1,
  "scope": {
    "language": "example",
    "library": "demo",
    "version": "1.0",
    "target": "portable"
  },
  "provider": "synthetic-example",
  "symbols": [
    {"id": "demo", "kind": "module", "name": "demo", "signature": "module demo"},
    {"id": "demo.run", "kind": "function", "name": "run", "signature": "run()"}
  ]
}
```

All scope fields, provider and declaration fields are nonempty. IDs are unique opaque strings; a provider owns their stability and signature normalization. The optional boolean `deprecated` is part of the declaration fingerprint. A missing deprecation flag is not independent proof that an API is current.

```bash
bibliomatics inventory --input metadata/inventory.json
```

The command validates the inventory and prints each declaration with its SHA-256 fingerprint, based on the normalized Go JSON encoding of the scope and symbol. Changing the language/library/version/target, ID, name, kind, signature or deprecation flag changes that declaration's fingerprint. The inventory must be regenerated from the intended provider and toolchain.

## Go export-data provider

```bash
bibliomatics inventory --go-package io --go-package strings --output build/inventory.json
```

This provider uses the installed Go toolchain with module resolution, proxy downloads, automatic toolchain switching and cgo disabled. It calls `go list -deps -export` and imports compiler export data with the standard library's go/types facilities. It requires a compatible installed Go compiler and may populate its build cache. Only explicit standard-package selections are accepted; the selection is part of the library scope. The effective version and target settings are recorded.

It inventories exported package-level constants (including values), variables, functions, types, declared methods, explicitly declared interface methods and direct exported struct fields of named non-alias types. The package itself is also an inventory row. It does not inventory every promoted member, alias member, generic instantiation, cgo-only declaration, source-level deprecation comment, or all platform variants. The provider is not a completeness claim about the entire Go standard library. Select and document the intended scope. Do not run tools from untrusted PATH entries.

Other languages can produce the same inventory JSON using their own compiler, documentation or source analysis tooling. No language-specific assumptions enter the reconciliation engine.

## Coverage plan

The plan is a versioned object with the identical scope and a `rows` array. For example, the first draft of a plan may contain:

```json
{
  "schema_version": 1,
  "scope": {
    "language": "example",
    "library": "demo",
    "version": "1.0",
    "target": "portable"
  },
  "rows": [
    {"id": "demo", "status": "planned"},
    {"id": "demo.run", "status": "drafted", "section": "target"}
  ]
}
```

| Status | Requirements |
| --- | --- |
| planned | Known ID; optional valid section |
| drafted | Known ID and valid section |
| reviewed | Valid section, reviewer, evidence, current declaration fingerprint |
| complete | Valid section, reviewer, evidence, current declaration fingerprint |
| excluded | Rationale, reviewer, evidence, current declaration fingerprint; no section |
| unplanned | Derived when no row exists |
| invalid | Derived when a row fails validation |

Record the reviewer, meaningful evidence reference, and fingerprint from the reviewed declaration for reviewed, complete and excluded states. Do not automate approval by blindly copying updated fingerprints. Review must also account for manuscript changes: the declaration fingerprint binds the API, not the content of the section or truth of the evidence. Reviewer strings are recorded attestations, not authenticated identities.

```bash
bibliomatics coverage --inventory metadata/inventory.json \
  --plan metadata/coverage-plan.json --document build/document.json \
  --report build/coverage.json
```

The command reports all inventory IDs, their current fingerprints, status, section and recorded review evidence. Unknown or removed IDs, duplicates, mismatched scope, invalid anchors and stale review fingerprints are findings. It reports unplanned items explicitly. Without `--release`, valid incomplete plans succeed; with `--release`, every item must be complete or explicitly excluded, with no findings. Exclusions are counted separately and never treated as written coverage.

The report is tied to its normalized document snapshot. Use the exact same snapshot when generating indexes, and regenerate the report if the manuscript changes. The dashboard validates report accounting and evidence fields; it does not independently verify the provider, review process, evidence truth or source freshness.

## Try the public synthetic example

After building the toolkit and preparing the parser image as in [quickstart](../quickstart.md):

```bash
build/bibliomatics parse --root tests/fixtures/asciidoc/nested --entry book.adoc \
  --image booktool-parser:local --output build/nested.json
build/bibliomatics inventory --input tests/fixtures/inventory/inventory.json
build/bibliomatics coverage --inventory tests/fixtures/inventory/inventory.json \
  --plan tests/fixtures/inventory/plan.json --document build/nested.json \
  --report build/coverage.json
```

The supplied plan is intentionally incomplete. Adding `--release` must fail. CI exercises reviewed-complete and exclusion cases using synthetic evidence only, plus stale declaration fingerprints and a real installed-Go inventory. No automated test represents actual editorial approval.

For a small standalone walkthrough, see [API coverage tutorial](../../examples/api-reference/README.md), including valid incomplete coverage, release denial and an invalid anchor.
