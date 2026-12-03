# KG feasibility experiment (not a supported module)

This isolated experiment uses official GCF Go source pinned at [60359da93a77656bb146b8824724725b7c571777](https://github.com/blackwell-systems/gcf-go/commit/60359da93a77656bb146b8824724725b7c571777), with the existing Bibliomatics concept report as the source. No runtime import or dependency in the root module. The local module replacements are deliberate: use the exact independently checked-out source, no floating module download.

The workflow builds the normal CLI, generates the positive and reversed reports using the actual parser, tests deterministic typed topology, checks the official graph and generic codec round trips, and records compact JSON versus graph/generic UTF-8 byte counts and full metadata-sidecar cost. A negative case must retain different findings despite equal topology. This is a narrow initial experiment, not full publication graph semantics, measured tokens or LLM evaluation.

Reproduce from repository root with reviewed Go and Docker:

```sh
mkdir -p build
go build -o build/bibliomatics ./cmd/bibliomatics
docker build -t booktool-parser:local - <<'DOCKERFILE'
FROM ruby:3.3-slim@sha256:cda9dadf8f3f78c2e0021dc2932170ddf461ff1269ab96e0f931320a315c7b7c
RUN gem install asciidoctor -v 2.0.23 --no-document
DOCKERFILE
bash examples/concept-dependencies/verify.sh
git clone https://github.com/blackwell-systems/gcf-go.git studies/knowledge-graph/.upstream/gcf-go
git -C studies/knowledge-graph/.upstream/gcf-go checkout --detach 60359da93a77656bb146b8824724725b7c571777
test "$(git -C studies/knowledge-graph/.upstream/gcf-go rev-parse HEAD)" = 60359da93a77656bb146b8824724725b7c571777
cd studies/knowledge-graph
GOWORK=off GOPROXY=off go test -mod=readonly -v ./...
GOWORK=off GOPROXY=off go run -mod=readonly . -report ../../build/concept-dependencies/concepts.json -negative ../../build/concept-dependencies/reversed-concepts.json
```

Do not point this experiment at private manuscripts or arbitrary paths supplied by an agent. Use only the public fixture reports. The graph encoding is not an authority or proof of a valid manuscript. Metadata sidecar contains exact input bytes, and the comparison includes those bytes and envelope overhead. See [roadmap](../../docs/knowledge-graph-study.md).

## Initial measured checkpoint and extended experiment

[Initial CI](https://github.com/blackwell-systems/bibliomatics/actions/runs/47183750806) passed on faaa3a3. Both positive and reversed fixtures had 4 nodes, 3 edges, 623-byte object JSON topology and 324-byte GCF graph. The valid case had zero findings; reversed had two. Valid full exact-report JSON 2395 bytes, generic 2140, graph plus exact-report sidecar 2120; negative 2667/2412/2392. These are byte counts, not model tokens, and repeated object keys plus raw report strings are not the strongest semantic baseline.

Extended study: public acceptance manuscript, parser blocks and local cross-reference targets, dependency relations, exact source digests and structured report metadata, graph/object JSON/positional JSON/generic GCF comparisons. Synthetic deterministic prerequisite DAGs at 32, 256 and 1024 nodes with fanouts 1 and 8 stress topology only. Positional JSON uses zero-based endpoint references and checks exact reconstruction. Token counts use tiktoken 0.12.0 cl100k_base and o200k_base with format instructions and common prompt, not API framing, real model billing or model evaluation. Global dependencies remain explicit source metadata; local cross-reference edges collapse duplicate conversion callbacks and are not occurrence counts. Cross-document references, snapshot binding and production graph queries remain out of scope. Extended CI pending; no adoption decision.

## Extended benchmark evidence (09dae26)

[CI run 47184398937](https://github.com/blackwell-systems/bibliomatics/actions/runs/47184398937) passed real parser fixtures, dependency-impact parity, codec round trips and token counts. Public acceptance: 22 nodes and 37 edges. Counts include common prompt and format instructions; exclude API chat framing. No model calls.

| Case | cl100k JSON rows | cl100k GCF graph | o200k JSON rows | o200k GCF graph |
| --- | ---: | ---: | ---: | ---: |
| Public topology | 666 | 649 | 667 | 649 |
| Public full metadata | 2249 | 2308 | 2295 | 2353 |
| 32 sparse | 870 | 791 | 901 | 791 |
| 32 dense | 2571 | 2303 | 2791 | 2303 |
| 256 sparse | 6694 | 5943 | 6949 | 5943 |
| 256 dense | 22507 | 20001 | 24519 | 20001 |
| 1024 sparse | 26709 | 23681 | 27732 | 23681 |
| 1024 dense | 91207 | 81046 | 99363 | 81046 |

Public object JSON 1336/1339 topology tokens; full object JSON 2919/2967; GCF generic full 2565/2585 (cl100k/o200k). Relative to positional JSON, GCF graph saves 2.6–2.7% on public topology and costs 2.5–2.6% more with full metadata; synthetic o200k savings 12.2–18.4%. The measured workloads do **not** meet the proposed 20% median savings gate versus compact positional JSON. Do not adopt GCF as the default from these results. A larger, representative and bounded query corpus and overlapping-session experiments remain separate.

## KG4 evaluation harness (offline)

The next candidate creates 26 tasks: 16 curated topology questions (direct/transitive prerequisites, reverse impact, empty answers, irrelevant predicate), four actual concept validator questions, and six synthetic explicit stale/unavailable/truncated evidence-boundary questions. Curated graph templates share a structure under different labels: they are not independent publication domains. The two manuscript fixtures have already been used for codec development; treat those tasks as regression, not genuinely unseen evidence. The study runner separates opaque randomized request IDs and prompt files from the oracle, requires strict status/items JSON, reports exact-match accuracy, incomplete runs and paired deltas with task-clustered bootstrap intervals. Answer key for curated topology is literal; actual report findings/definition events supply the validator oracle. No model calls, costs, outcomes or statistically powered noninferiority claim. The request bundle is suitable for an authorized independent evaluation, not automatic proof of adoption. Report models, versions, sampling settings, repeats, real usage and latency separately. Expand distinct held-out publication domains and prompt injection cases before a final positive adoption decision.

### Offline evaluation protocol

The workflow generates separate request and oracle artifacts. Give only blinded requests to the evaluated model; do not give it the oracle or source task definitions. Record each response as JSONL containing `request_id`, `model` (exact version/config identifier), `repeat` (integer), and `response` (parsed status/items object; null if malformed). Use identical system settings and no extra tools, one independent context per request. Retain raw output and usage separately. Score locally:

```sh
python evaluate.py score oracle.jsonl responses.jsonl
```

Repeat complete randomized blocks, record missing/failing requests, and do not tune against the oracle. The scorer itself is tested with synthetic responses, never counted as model evaluation.

## Session and delta experiment

The KG4 harness passed [47185018262](https://github.com/blackwell-systems/bibliomatics/actions/runs/47185018262), generating 88 blinded requests across 26 tasks and passing scorer tests; no models called. The next candidate compares six arms over ten-turn windows at 32 and 128 nodes, fanout 1 and 8, shifts of 0, 1/8, 1/2 and a full window, with forced cache reset on turn 6. Fixed-window workloads alternate a relationship edit. All graph payloads are topology-only, unranked and all-target, not full publication snapshots. New-input token totals include format instructions once and explicit scope/turn/reset frames; they do not measure context replay, prompt cache pricing, model accuracy or API framing. Use independently reconstructed positional JSON full, JSON dictionary and named-endpoint positional JSON deltas as controls, plus GCF full, session and delta. All delta receivers check base/new pack roots and exact topology; a forced reset starts a full snapshot. The pinned GCF Decode does not resolve bare session refs, so the study has a restricted independent receiver that expands cached declarations and checks the result using official Decode. No production protocol or multi-agent session cache is approved. Numeric-index JSON deltas, query-specific ranking/changed node metadata, full evidence sidecars and session provenance binding are further work; these results cannot establish broad incremental wire superiority. CI pending.

## Verified session results and stronger controls

[Session CI 47185955464](https://github.com/blackwell-systems/bibliomatics/actions/runs/47185955464) passed reconstruction, wrong-base and missing-cache tests. Ten turns, 128-node dense topology, o200k_base new-input tokens:

| Overlap | Full JSON rows | Full GCF | JSON dictionary | GCF session | JSON named delta | GCF delta |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| 100% with relationship edits | 122541 | 100400 | 106953 | 91214 | 25865 | 21482 |
| 87.5% | 122506 | 100355 | 109358 | 92321 | 74222 | 61485 |
| 50% | 122507 | 100356 | 116655 | 95778 | 220530 | 182449 |
| 0% | 122508 | 100357 | 126384 | 100387 | 402925 | 333356 |

GCF delta saves 16.9% versus named JSON delta for fixed nodes and 82.5% versus full JSON; the latter conflates incremental transport and encoding. Deltas are substantially worse than full snapshots under high churn. GCF session also loses to JSON dictionary for sparse fixed-node cases (128 nodes: 22254 versus 20773). This evidence supports bounded adaptive transfer rather than a blanket session/delta rule.

Next control adds a base-root scoped numeric-index positional JSON delta, independently reconstructed and recanonicalized each turn. Two adaptive arms select the smaller UTF-8 byte-size representation (full or delta), including explicit mode; forced resets always select full. This is a simple causal policy, not a hindsight token-minimizing oracle. The new tests validate wrong base/target and exact reconstruction. Still topology-only, synthetic, immutable node fields and no live model evaluations. CI pending. Production default remains JSON pending KG5; no GCF dependency in core.
