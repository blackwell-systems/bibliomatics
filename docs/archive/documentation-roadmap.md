# Documentation roadmap D0–D11

Documentation is a parallel engineering workstream, not final release polish. A first-time reader should understand the project quickly, run a minimal fixture, and discover deeper material as needed. Preserve existing URLs and compatibility identifiers.

| Phase | Scope | Status |
| --- | --- | --- |
| D0 | Reconcile current status and trust boundaries | Current README, master/agent/runtime/persistence/CLI roadmaps, architecture, installation, troubleshooting and release boundaries reconciled; continuous review required |
| D1 | README hierarchy and early quickstart | Implemented |
| D2 | Installation and platform compatibility | Guide implemented and optional provider scope reconciled |
| D3 | Actual public fixture screenshots and automated capture | Real artifact catalog and six-view capture implemented; explicit provenance import helper added; actual pinned images pending |
| D4 | Glossary and conceptual foundations | Initial glossary implemented |
| D5 | Context, component, execution, persistence and trust diagrams | Five conceptual views implemented; diagram render review pending |
| D6 | Runnable user-oriented examples | Concept-dependency, API coverage and multi-language success/failure tutorials added to integrated CI; integrated rehearsals passed; further examples pending |
| D7 | Operational and persistence navigation | Persistence overview, operator guide, troubleshooting, optional SQLite build instructions and audience navigation reconciled |
| D8 | Agent discovery, recipes, capability and schema references | First workflow, llms.txt and CLI JSON catalog, shared flag metadata, four-shell completion and generated flag-reference accepted; service capability/schema reconciliation pending |
| D9 | Automated documentation verification | CLI table, generated command catalog drift test, automatic docs/examples link discovery and screenshot checks implemented; integrated checks passed; anchors and external links remain |
| D10 | Hugo/GitHub Pages documentation site | Local Hugo single-source preview accepted (47153512035); no deployment; diagram and accessibility review pending |
| D11 | Self-verification using Bibliomatics | Accepted initial CLI overview projection: all top-level commands drafted, omission detected, release denied (47155137009); nested/flag coverage pending; no general Markdown support |

Keep tests and screenshots based on public synthetic inputs. Check documentation links, flags, examples, terminology, statuses, diagrams and schemas against real implementation. Historical identifiers are compatibility-sensitive; never globally rename them. Technical acceptance, previews and planned work must remain visibly distinct. Preserve the root standard-library constraint and separate user guides from implementation contracts.

See [documentation home](../README.md), [maintenance](../documentation.md) and [master roadmap](../../ROADMAP.md).

Native CLI multi-shell adapter and generated discovery acceptance passed on c9b6ab1 (47156816879); wider interactive platform coverage remains separate from documentation correctness.
