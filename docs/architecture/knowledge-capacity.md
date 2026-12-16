# Knowledge graph capacity and compatibility

Use the default for ordinary inspection. If a verified reference manuscript exceeds the base graph budget, a local operator can opt in for one invocation or one Studio process.

```sh
bibliomatics inspect --root . --plan plan.json --run-dir run \
  --large-knowledge --operation knowledge-overview
bibliomatics serve --root . --plan plan.json --run-dir run \
  --edition light --allow all-read --large-knowledge
```

Supply the actual edition, plan and sealed run. Repeat the flag on subsequent CLI queries. Keep using the receipt and graph digests from the overview. Removing the flag restores default admission. When embedding the service, use the copy returned by `inspection.WithLargeKnowledge()` at trusted startup. The original binding stays unchanged. A query, receipt or manuscript cannot select a profile. The optional MCP launcher continues to use the default.

## Admission policy

| Limit per base projection | Default | Large |
| --- | ---: | ---: |
| Combined document, concepts and dependency reports | 8 MiB | 32 MiB |
| Cumulative graph fields | 4 MiB | 32 MiB |
| Canonical graph JSON | 8 MiB | 64 MiB |
| Nodes including anchors, files and entries | 30,000 | 60,000 |
| Edges | 150,000 | 150,000 |
| References per node or edge | 16 | 16 |
| Bytes per label | 4,096 | 4,096 |

A block with a recorded path normally contributes both a containment and a source-file edge. Each carries provenance. The large profile allows space for those repeated fields and for anchors beyond the document block count. The existing edge ceiling accommodates two edges per block even at 60,000 blocks, with room for other relationships. Every limit applies independently. A dense document can hit a limit earlier.

1. The service checks capabilities and current evidence. The 1 GiB allowance covers nested evidence-reader work including freshness rechecks. Receipt lookup allows 32 MiB. Verified artifact reads allow at most 64 MiB each. For the three base reports the reader passes the remaining combined allowance and the projector independently checks their sum and hashes.
2. The document decoder retains its 64 MiB, 250,000-node and 1,000,000 semantic-event collection limits. Projection checks document nodes, anchors and concept vertices against the selected node limit, and inline events, concept edges and events against the edge limit. The builder also checks distinct graph identities across reports.
3. Construction charges scope, IDs including both endpoints of every edge, predicates and every reference field, including repeated values. The final byte check includes JSON syntax and escaping after canonical sorting and marshaling. An excess fails the operation without returning a partial graph. An oversized verified file can return `ErrFileLimit` before decoding. Projection `ErrLimit` maps to service `ErrResponseLimit`.
4. Only a current matching receipt after interpretation permits data to be returned. Capabilities, context cancellation, graph and receipt identity checks, schema and digest inputs are unchanged. Separate coverage and editorial reports and overlay graphs retain their default budgets, as does historical projection.

The strict query decoder accepts 8 KiB. The service checks an 8 MiB encoded response envelope. Node and overlay pages retain 64 rows and 1 MiB maximum. Traversal retains 256 nodes, 1,024 edges, 16 hops and 1 MiB, with explicit boundaries for smaller walks. Atlas retains 32 nodes, 128 edges and 1 MiB. Individual adapters can impose tighter limits. These are views of the full admitted graph. A large graph is never returned as an enlarged query payload.

Each service request reprojects the graph. Allow memory for decoded data, maps, sorting, serialization and concurrent callers. The limits bound admission and output. Peak process memory can exceed the canonical byte limit, particularly during marshaling. Start with one request at a time on a memory-constrained host.

## Compatibility report

Baseline `04b08395207b8ccebe6be0e34574448338f5a8c3`, implementation `724ab0e82708a01b858ab1634ba7a37465e221dd`. Local checks used Go 1.27.4 on Darwin arm64, Apple M1 Pro.

- Both profiles produced identical 7,337-byte small graphs matching baseline SHA-256 `079b7308a9ae3697d46e856da415a3094ddf28bed702a4f5184799ff13e9f92d`. Public Docker parser acceptance produced 25 nodes, 49 edges and 22,850 canonical bytes. Baseline and both candidate CLI modes emitted identical overview output on the same sealed run.
- A separate CLI check added 20,000 synthetic paragraphs to the public reports. Both default CLIs exited 1 with the same evidence file limit. The opt-in returned 20,025 graph nodes.
- The automated large fixture contains 32,000 blocks across 80 files, including 1,600 named sections. The three reports total 14,151,257 bytes. The fixed-scope graph contains 33,682 nodes, 65,681 edges and 31,469,051 canonical bytes. Service scope depends on the binding and receipt, so its digest and encoded length can differ.
- Formatting, vet and the complete root test and race commands passed locally (26 tested packages). The optional MCP, AWS and PostgreSQL modules passed vet, tests and race checks on Darwin. SQLite passed the same checks with the extension-loading exclusion tag on Linux arm64 in Docker. Environment-dependent external integrations were not provisioned by these commands.
- Tests cover aggregate input, construction, count and serialized rejection, unchanged authorization, inherited read budgets, stale receipt and graph identities, last-page access, final-block source and containment provenance, cancellation and query limits.

| Synthetic workload | Median of three single iterations | Peak process RSS in bytes |
| --- | ---: | ---: |
| Project reports | 406.9 ms | 306,249,728 |
| One-hop traversal on a built graph | 14.8 ms | 306,937,856 |
| Sealed overview via service Query | 536.9 ms | 317,685,760 |

The timer excludes fixture setup. RSS includes setup and runtime memory across all three samples in each process, including graph setup for traversal. The sealed timing includes evidence checks and projection. These local observations are neither worst-case bounds nor performance guarantees.

## Independent verification

From a clean candidate checkout, run the following commands. The standalone test binary keeps compiler memory out of the RSS measurement. On Linux use `/usr/bin/time -v` and convert the reported KiB to bytes.

```sh
go vet ./...
go test -count=1 ./...
go test -count=1 -race ./...
go test -run '^$' -bench . -benchmem ./internal/knowledge ./internal/service
mkdir -p build
go test -c -o build/service.test ./internal/service
for b in project traverse sealed; do
  /usr/bin/time -l build/service.test -test.run '^$' \
    -test.bench "^BenchmarkLargeKnowledge$/^$b$" -test.benchmem \
    -test.benchtime=1x -test.count=3
done
```

For consumer validation, build a separate candidate CLI. Keep the existing pin and receipt intact. Compare default and opt-in overview output using the same small current run, root and plan. If the CLI is itself a declared input, generate a fresh independent run for that binary and expect receipt-dependent identities to change. On the large run confirm current status, follow node pages with both digests, inspect a known block and compare its parent, source path and report locator to the verified document. Change one digest and require rejection. Preserve any failure for review. Local testing does not establish hosted CI, consumer acceptance or release approval.
