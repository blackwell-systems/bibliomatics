# NP0 parser profile

This research harness measures the existing Asciidoctor 2.0.23 parse,
semantic extraction and HTML conversion path for
[#52](https://github.com/blackwell-systems/bibliomatics/issues/52) NP0,
independently of PDF pagination. It uses public synthetic fixtures only and
does not change the production parser, document schema or any gate.

**Status: no measurements exist yet.** Results appear only after the
[workflow](../../.github/workflows/parser-profile.yml) runs on a hosted runner.
Do not quote numbers from the offline test, which uses fake tools.

## Fixtures

[corpus.py](corpus.py) loads `manuscript()` from the
[PL0 pagination fixture](../pagination/README.md) read-only, so both research
tracks use the same text at the same nominal scales (16, 100, 500, 1000 and
2000). The report records the generator's SHA-256. Each scale has three
variants with identical converted content:

| Variant | Layout |
| --- | --- |
| `monolithic` | The PL0 `book.adoc` unchanged. |
| `split` | Header and part headings in `book.adoc`, each chapter in `chapters/unit-N.adoc` through `include::`. |
| `tagged` | `split`, plus every listing body included by tag from `chapters/code/unit-N.py` through an attribute-valued target (`{codedir}`), and every station paragraph starting with an attribute reference (`{station-label}`). |

The `tagged` variant has roughly one include per station, so it exercises
include resolution, tag selection and attribute substitution at scale. Each
fixture root holds only its sources, `pulse.svg` and a minimal
`compatibility-v1` `bookcheck.json`. The report records file, byte, line,
word and include-directive counts over all source files, the same counts for
the flattened effective text, and parser-derived node, anchor, inline-event
and include-event counts from the snapshot.

## Stages

Every stage runs as a fresh command and is timed by the harness, in this
order, for each fixture and repetition.

| Stage | Command | What it isolates |
| --- | --- | --- |
| `convert-html` | `asciidoctor --timings` | Plain HTML conversion on the host, with Asciidoctor's own read+parse and convert times. |
| `convert-print-index` | same, `-r print_index.rb` | Cost of the native print-index extension. |
| `extract-host-plain` | `ruby asciidoc_ast.rb` | The bundled extractor on host Ruby, as `ci.yml` runs it. |
| `extract-host` | `ruby -r hooks.rb asciidoc_ast.rb` | Same, with phase timers. |
| `extract-container` | `docker run` with the production flags | The extractor in the parser image, with phase timers. |
| `extract-exec` | `docker exec` into a warm container | Same, without container creation. |
| `parse` | `bibliomatics parse` | The real end-to-end path: scratch extraction, Docker, decode, validation and JSON output. |
| `document`, `lint`, `references` | `bibliomatics` on the `parse` snapshot | Native checks that consume a snapshot, without parsing. |
| `dependencies`, `check` | `bibliomatics` with `--parser-image` | Commands that parse again internally, plus their checks. |
| `check-fill` | `check --snapshot-cache DIR --snapshot-policy parse-on-miss` | A check that parses and stores a [reusable snapshot](../../docs/architecture/parser-validation.md#reuse-parse-snapshots) in a fresh directory. |
| `check-reuse`, `dependencies-reuse` | same directory, `--snapshot-policy require` | The same commands reusing that snapshot without parsing. |

Each repetition also runs floors: `ruby -e ''`, `require 'asciidoctor'`,
`asciidoctor --version`, the same two Ruby commands in a fresh container, and
`ruby -e ''` through `docker exec`.

[hooks.rb](hooks.rb) is loaded with `ruby -r` around the unmodified extractor.
It prepends timers on `Asciidoctor.load_file`, `AbstractBlock#find_by`,
`Document#convert` and `JSON.pretty_generate`, each calling `super` with the
original arguments. The harness requires the hooked output to be
byte-identical to `extract-host-plain`. Phases are:

| Phase | Interval |
| --- | --- |
| `library` | Loading Asciidoctor and JSON. |
| `setup` | The extractor's remaining requires, option parsing and path checks. |
| `load` | `load_file` with `sourcemap: true`: reading, includes, attributes and block parsing. |
| `walk` | The node walk, including `find_by` and title conversion. |
| `convert` | The full HTML conversion the extractor runs for warnings (output discarded). |
| `resolve` | Anchor collection and inline event ownership. |
| `serialize` | `JSON.pretty_generate`. |
| `write` | Writing the snapshot to standard output. |

Ruby boot before the hook is read from `/proc/self/stat` at clock-tick
resolution (usually 10 ms). For container and exec stages the summary reports
`Outside`: elapsed time minus boot and the timed window, which is container
create, start and teardown (or exec setup).

`asciidoctor --timings` in 2.0.23 prints only combined read and parse,
convert, and their total. It does not report write time. `bibliomatics parse`
offers no timing output, which is why the extractor phases come from the
harness timers.

## Reuse baselines

After the repeated stages, three long-lived processes handle every fixture
several times ([reuse.rb](reuse.rb)):

- `reuse-api-host`: one Ruby process converts each document through the public
  API with an `Asciidoctor::Timings` object, giving separate read, parse and
  convert times.
- `reuse-fork-host` and `reuse-fork-container`: one process preloads the
  libraries and forks a child per document that loads the unmodified
  extractor. The extractor is a one-shot script with global state, so it is
  never run twice in one process. The container run uses the production
  flags.

Comparing a fresh container, a warm container and a forked child quantifies
the fixed cost a persistent parser process could remove, using existing
tools only. Output is hashed in memory, not written.

## Accounting and limits

- Elapsed time is monotonic wall time around one command. CPU time and peak
  RSS come from `wait4` for the child and the descendants it waited for.
  Container processes belong to the Docker daemon, so `extract-container`,
  `parse`, `dependencies` and `check` CPU and RSS cover only the client
  processes. In-container CPU, garbage collection and peak RSS (`VmHWM`) come
  from the timers and appear in the stage `profile`.
- With `--drop-caches`, the harness runs `sync` and drops the Linux page cache
  (`sudo -n`) before every stage of the first repetition, and labels those
  samples `cold`. Otherwise the first repetition is labelled `first`. The
  page cache is then usually warm from installation and image build.
- The host and the image may run different Ruby versions. The report records
  both. Host stages and container stages are therefore compared as separate
  environments, and differing snapshot bytes between them are reported, not
  failed.
- Timers measure only the first outermost call of each wrapped method and
  count all calls. A method called earlier than expected, for example a nested
  document conversion during the walk, would shift a phase boundary. The PL0
  fixture has no nested AsciiDoc table cells.
- The `parse` minus `extract-container` difference comes from separate runs.
  It approximates the Go and wrapper cost and can be negative within noise.
- `check` exits 1 when it reports blocking findings. The harness accepts that,
  records the count and keeps standard error, unless the report shows
  `check_scope.manuscript_unavailable` or is missing, which fails the stage.
  Any other unexpected status also marks the stage failed. Failed samples are
  excluded from statistics, listed in the summary, and fail the run.
- The summary prints "client only" instead of CPU and RSS for Docker-based
  stages; the extraction phase table reports in-container Ruby CPU and peak
  RSS.
- Repeat outputs larger than 1 MiB are removed after hashing. The first
  repetition keeps every output for inspection.
- This harness measures parsing, extraction and HTML conversion only. It says
  nothing about pagination, which [#51](../../docs/architecture/parallel-pagination-roadmap.md)
  measures separately.

## Consistency checks

Fixture files are dated one hour in the past after generation, because a
snapshot is not stored when an input changed within two seconds of the parse.
Contents are unchanged. The reuse stages therefore measure the best case: a
build that regenerates inputs before every run would parse again.

The run fails unless:

- hooked and unhooked host extraction produce identical bytes;
- fresh-container, warm-container and forked extractions produce identical
  bytes for each fixture;
- required outputs are byte-identical across repetitions;
- each reuse process produces identical output on every iteration;
- each `split` and `tagged` fixture yields the same HTML, print-index HTML and
  print-index targets as `monolithic` at the same scale, and the same snapshot
  after removing the documented differences: node `path` and `line`, inline
  `source_path` and `source_line`, `includes` and `include_events`, with the
  tagged header attributes substituted into raw `prose_source` and
  `title_source`;
- for every fixture and repetition, `check-fill` parsed and stored every
  document, `check-reuse` reused every document, both reports equal the fresh
  `check` report apart from their `snapshots` record, and
  `dependencies-reuse` printed exactly what `dependencies` printed.

API versus CLI HTML identity and host versus container snapshot identity are
reported for information only.

## Run

On GitHub, dispatch the manual workflow. Start with the default 16 and 100
scales, then increase one step at a time.

```sh
gh workflow run parser-profile.yml -f scales=16,100 -f repetitions=3 \
  -f reuse_iterations=5 -f drop_caches=true
```

The job summary shows the generated tables. The artifact contains
`report.json` (every sample, identity, checks and summary), `summary.md`, the
generated fixtures and per-run outputs and standard error.

Locally on Linux, use Python 3.10+, Ruby with Asciidoctor 2.0.23, Docker, Go
1.27.4 and a trusted local parser image built from
[parser.Dockerfile](../../docker/parser.Dockerfile). Run from a clean checkout
with a fresh output directory:

```sh
python3 -m unittest discover -s examples/parsing
mkdir -p build
CGO_ENABLED=0 go build -trimpath -buildvcs=true -o build/bibliomatics ./cmd/bibliomatics
python3 examples/parsing/parser_profile.py --tool build/bibliomatics \
  --image YOUR_LOCAL_PARSER_IMAGE --out build/parsing --scales 16 --repetitions 2
```

The unit tests run offline with [fake tools](fake_tools.py) and check the
fixtures, report parsers, container flags against the production source, and
the whole orchestration.

## Recorded results

NP1, the survey of existing non-Ruby implementations and the proposed differential measurement, is in [np1-survey.md](np1-survey.md).

[Run 50047915455](https://github.com/blackwell-systems/bibliomatics/actions/runs/50047915455) (2da85c2, scales 16 to 2,000, three variants, three repetitions) passed every required check.

| Monolithic fixture | Words | `parse` (s) | `convert-html` (s) | `document` / `lint` / `references` (s) |
| ---: | ---: | ---: | ---: | --- |
| 500 | 16,995 | 0.772 | 0.279 | 0.025 / 0.027 / 0.034 |
| 1,000 | 33,995 | 1.330 | 0.430 | 0.043 / 0.048 / 0.061 |
| 2,000 | 67,995 | 2.428 | 0.695 | 0.079 / 0.088 / 0.114 |

At 2,000 pages, in a fresh container:
- load (parse with sourcemap) took 0.50 s, walk 0.77 s, convert 0.14 s, and the snapshot write 0.30 s;
- the tagged variant with 2,000 includes raised load to 2.46 s;
- a forked warm process took 1.74 s against 2.36 s for a fresh container;
- `dependencies` and `check` each repeat a full parse.

The [issue #52 summary](https://github.com/blackwell-systems/bibliomatics/issues/52#issuecomment-7805722184) gives the interpretation.
