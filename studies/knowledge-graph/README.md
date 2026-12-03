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
