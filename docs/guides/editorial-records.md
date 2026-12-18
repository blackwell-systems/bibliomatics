# Editorial records: claims, findings, reviews and source lint

This guide covers four tools:
- **Fast checks:** `document --claims` and `--findings` check registries before commit.
- **Claim transitions:** `claims promote` and `claims reopen` record claim status changes.
- **Review records:** `reviews` keeps them current as the text changes.
- **Source lint:** `lint` catches inline AsciiDoc that would render different technical text.

All of them work on files in your repository and on a parsed snapshot. None needs a database or service.

None of these tools records approval. A verified claim, a resolved finding or a fresh review is the recorder's statement, and publication approval stays with the author and editor.

## The registries

| Registry | Configured as | Holds | Status lives here |
| --- | --- | --- | --- |
| Claims | `claims` | Technical claims with evidence and `pending` or `verified` status. A verified claim also needs `verified_against`. | Yes |
| Findings | `findings` | Review findings with severity and `open`, `resolved` or `accepted` status. A closed finding needs a `resolution`. | Yes |
| Reviews | `reviews` (optional) | Records of reviews of exact section content, with the findings each review observed | No: findings keep their status in the findings registry |

See the [configuration reference](../reference/configuration.md) for paths and fields.

To adopt these records in an existing book, add each technical claim as `pending`, run `document --claims --findings` before each commit, record checked claims with `claims promote` (previewed with `--dry-run`) and the snapshot, bind claims that were already verified once with `claims bind`, and give reviewed sections explicit anchors. After edits, `claims status` and `reviews status` show what is stale. The sections below cover each step.

## Catch registry errors before commit

`check` blocks a verified claim without `verified_against`, a closed finding without a resolution, unknown section anchors, and malformed review records. The same rules run without Docker against an existing snapshot:

```bash
bibliomatics document --input build/document.json \
  --claims metadata/claims.json --findings metadata/findings.json \
  --reviews metadata/reviews.json --registry metadata/coverage.json
```

`--claims`, `--findings` and `--reviews` apply check's integrity rules and messages. They never apply release rules, so pending claims and open findings pass. `--registry` checks only that each row's `section` names an existing anchor. This command is cheap enough for a pre-commit hook.

## Record claim transitions

Promote reviewed claims together with what they were checked against, instead of hand-editing status:

```bash
bibliomatics claims promote --registry metadata/claims.json \
  --ids alpha-claim,beta-claim \
  --verified-against "Library v1.2 docs and source; review at <revision or URL>" --dry-run
bibliomatics claims promote --registry metadata/claims.json \
  --ids alpha-claim,beta-claim --verified-against "Library v1.2 docs and source; review at <revision or URL>"
```

**What it changes:** only the named rows. Key order, unknown fields, spacing, escapes and the trailing newline stay exactly as they were, and the file is replaced atomically.

**When it refuses:** the whole request is refused, and nothing written, if an ID is unknown or repeated, a claim is not `pending`, the value is empty, or an edited row would fail `check`.

**Reopening:** `claims reopen` returns verified claims to `pending` and removes `verified_against`; the old value stays in version control history.

### Keep verified claims current

Pass the snapshot when promoting, so the claim records the content it was verified against:

```bash
bibliomatics claims promote --registry metadata/claims.json --ids alpha-claim \
  --verified-against "Library v1.2 docs; review at <URL>" \
  --document build/document.json --config bookcheck.json --revision "$(git rev-parse --short HEAD)"
```

**Existing verified claims.** Bind them once, at the revision whose content you state was verified. The command records that statement and the revision:

```bash
bibliomatics claims bind --registry metadata/claims.json --document build/document.json \
  --config bookcheck.json --revision <sha> --all-verified --dry-run
```

`--revision` must be a commit ID of 7 to 64 lowercase hexadecimal characters, such as the output of `git rev-parse --short HEAD`; anything else is refused before the registry is read.

**Checking freshness.** After later edits, `claims status` reports each verified claim as `fresh`, `stale` (its section or a dependency changed), `unbound` or `unknown`:

```bash
bibliomatics claims status --registry metadata/claims.json --document build/document.json --config bookcheck.json
```

A one-sentence correction makes only the claims in that sentence's section stale. Claims elsewhere stay fresh, including those whose examples, tests and figures are unchanged.

**Linking tests.** Add `"tests": ["examples/widget:TestZeroWidget"]` to a claim. `check` then reports a renamed or deleted test, and the test's package becomes part of the claim's binding, so editing the test makes the claim stale.

Staleness is reported, never enforced, and no binding or test link promotes a claim.

## Record reviews of exact content

A review record states that a review of a given role and method looked at exact section content and observed some findings:

```json
[{
  "id": "review-alpha-technical-1",
  "revision": "0123abc",
  "role": "technical",
  "method": "ai-assisted",
  "evidence": "https://example.com/review/1",
  "sections": [{"anchor": "sec-alpha", "version": "section-content-v1", "sha256": "<from reviews fingerprint>"}],
  "assets": [{"path": "book/figures/alpha.svg", "sha256": "<from reviews fingerprint>"}],
  "findings": [{"id": "alpha-wording", "observed": "open"}]
}]
```

The workflow for a review of a frozen revision:

1. **Parse.** Parse the reviewed revision (`parse` or your `ast-check` target).
2. **Fingerprint.** Produce the digests; never type them:

   ```bash
   bibliomatics reviews fingerprint --document build/document.json --sections sec-alpha,sec-beta --root . --config bookcheck.json
   ```

   With `--root` and `--config`, each section's dependencies are hashed too:
   - **Figures it shows:** for a generated figure, the template, theme stylesheets and generator declared in a `derived_assets` rule, so every theme variant is covered.
   - **Examples it includes:** the example's sources and expected output, plus its tests with `"example_scope": "directory"`, plus nested fixtures such as `testdata/` with `"tree"`. Hidden files such as `.DS_Store` are skipped.

   If any dependency cannot be resolved or hashed, the command fails and lists it. `reviews dependencies` shows the whole mapping.
3. **Record.** Write the review's findings into the findings registry with IDs, and add one review record per role. Each record names its role, its method (`human`, `ai-assisted` or `automated`), evidence such as the review comment URL, the fingerprints, and the findings it observed.
4. **Check freshness later**, after edits:

   ```bash
   bibliomatics reviews status --document build/document.json --reviews metadata/reviews.json \
     --findings metadata/findings.json --root . --config bookcheck.json --sections sec-alpha,sec-beta,sec-gamma
   ```

`status` reports each section as:
- `fresh`: the content and every dependency match;
- `stale`: the content or a dependency changed;
- `unknown`: a dependency was not recorded, cannot be read or cannot be resolved, so it is never assumed fresh;
- `missing`: renamed or removed;
- `not-reviewed`.

Each role keeps its own latest state, so a fresh layout review never hides a stale technical one. Findings are flagged as:
- *reopened*: observed resolved, then open again;
- *carried forward*: open across two or more reviews.

**What a one-sentence correction does.** Only the section containing the sentence goes stale. Every other section stays fresh, along with its included examples (tests and expected output included) and its figures in every theme. Nobody has to re-establish that unchanged material still applies. Editing one example file stales only the sections that include that example. Editing a theme stylesheet stales every section that shows a figure using it.

**Why one edit stays local.** A section fingerprint covers only that section's own content: its heading, prose, listing source, titles, IDs, cross-reference events and the resolved paths of its images. Line numbers, nested sections and source file paths are not covered. Editing one sentence therefore makes only its own section stale, and moving text elsewhere in a file changes nothing. Images are covered by resolved path, so a section fingerprints the same in the whole book and in a standalone entry.

**Prefer explicit anchors** for reviewed sections. Title-derived IDs (starting with `_`) change with the title, and a repeated heading such as "Further reading" names a different section in each entry. `fingerprint` warns about them.

### Show review state in readiness and Studio

Seal the report in your verification plan:
1. add the review registry to the plan's inputs;
2. run `reviews status ... --report {output}/reviews.json`;
3. list `reviews.json` as a required artifact.

Section readiness (`inspect --operation section-readiness`), the Studio section readiness view and MCP `get_section_readiness` then show each section's review state per role, and the book's reopened and carried-forward findings.

Review state is reported as facts only. It never adds a blocker or records acceptance, and a report made from a different snapshot is `inconsistent` and not joined.

**Rules of thumb:**
- **List all generator inputs.** A `derived_assets` rule must list every file the generator reads, including shared stylesheets.
- **Choose a scope.** Use `"tree"` when examples read fixture files from subdirectories.
- **Bind against one snapshot.** Bind and check against the canonical default snapshot, from a clean checkout.

**Not covered yet:**
- Claim freshness is not yet shown in section readiness, Studio or MCP; use `claims status`.
- Changes to attribute values, which can alter rendered text without changing any section's parsed source, are not detected.
- Toolchain and module versions are not covered; receipts record those.
- Explicit section acceptance is not implemented.

## Large registries and remote access

A registry is one ordinary JSON file, and the toolkit has no size limit for it. A synthetic registry of several megabytes, with thousands of claims, works with `document --claims`, `claims promote`, `claims bind` and `claims status`.

Other tools may have limits. GitHub's Contents API, for example, returns an empty `content` field for files over 1 MiB in its default JSON response. A workflow that fetches a registry remotely should:
- request the raw media type (`Accept: application/vnd.github.raw+json`), or read the blob through the Git blobs API, or read it from a clone with `git show <rev>:<path>`;
- verify what it fetched by its Git blob SHA (`git hash-object`), not by its size.

Do not minify or reformat a registry to stay under such a limit: that only delays it, and it makes diffs unreadable. Very large registries split across several files are not supported yet.

## Lint inline substitution traps

Some ordinary inline AsciiDoc renders different technical text with no warning. For example, inside a code span:
- `x <= y` becomes a double arrow;
- `./...` becomes an ellipsis character;
- `` `Widget`'s `` breaks the code span;
- `__init__` loses its underscores to italics.

`lint` finds these in a snapshot:

```bash
bibliomatics lint --document build/document.json --prose-dashes
```

Each finding names the file, line and column, the construct, what it renders as, and a fix. The usual fix is literal monospace (`` `+x <= y+` ``), or `{empty}` after a closing backtick. `--prose-dashes` also reports double hyphens in prose that render as em dashes. The command is advisory unless `--gate` is given.

The [CLI reference](../reference/cli.md#lint-inline-substitution-traps) lists every construct. It also explains why `lint` is a separate command rather than a `check` rule: adding a policy rule would invalidate existing check baselines.

## A routine that fits in a Makefile

```make
ast-check: build/document.json
	bibliomatics document --input build/document.json --claims metadata/claims.json \
	  --findings metadata/findings.json --reviews metadata/reviews.json --report build/document-check.json
	bibliomatics lint --document build/document.json --prose-dashes
review-status: build/document.json
	bibliomatics reviews status --document build/document.json --reviews metadata/reviews.json \
	  --findings metadata/findings.json --root .
```

[Guides](README.md) · [CLI reference](../reference/cli.md) · [Editorial engineering contracts](../architecture/editorial-engineering.md)
