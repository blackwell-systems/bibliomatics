# Glossary

These terms describe Bibliomatics' implemented publication engineering model and authority boundaries. See the linked contracts for precise rules.

| Term | Meaning |
| --- | --- |
| Publication workspace | Trusted root containing manuscript sources, examples, registries and declared inputs. |
| Semantic snapshot | Parser-derived, versioned document representation; see [document model](document-model.md). |
| Concept graph | Explicit concepts and declared prerequisite edges; see [concepts](concepts.md). |
| Inventory | Declared technical/API scope to reconcile against manuscript evidence; see [inventory](inventory.md). |
| Coverage disposition | Recorded treatment of an inventory item, including reviewed exclusions. |
| Verification plan | Trusted declared commands, inputs, outputs and edition for a verification run. |
| Receipt | Record binding executed checks to declared inputs and artifacts; not a signature or approval. |
| Freshness | Whether recorded evidence still corresponds to measured inputs and artifacts. |
| Capability | Explicit authorization for a class of operation; see [security](../security.md). |
| Operation profile | Operator-defined execution constraints and registered operation. |
| Ledger | Authoritative durable job transition model. |
| Quarantine | Fail-closed state after unresolved execution or persistence uncertainty. |
| Release readiness | Findings from available verification evidence; never publication approval. |
| State generation | Bounded canonical snapshot of job state at a monotonic revision. |
| Immutable result | Exact job-bound parser artifact published before terminal success. |
| Scratch | Host-local attempt/recovery working data, not committed evidence. |

See [evidence](evidence.md) and [persistence overview](../persistence-overview.md).
