# Bibliomatics Studio

**Development preview; G0/G1 browser integration and read-only drill-down verified; wider browser/accessibility acceptance remains pending.** Studio is a local, read-only browser workbench embedded in the core Go executable. It adds no Go module or frontend runtime dependencies. It displays the same receipt-bound service data as the CLI and MCP.

Build the core from the reviewed source checkout and prepare a current verification run using the [inspection quickstart](../inspection-quickstart.md), before the tampering exercise. From the repository root:

```bash
build/bibliomatics serve --root . \
  --plan examples/quickstart/verification.json \
  --run-dir build/inspection-demo --edition quickstart --allow all-read
```

For the public synthetic quickstart, an explicit convenience command prepares a fresh verified run and launches Studio: `bash examples/quickstart/studio.sh`. It requires the reviewed clean checkout, Go 1.27.4 and the local parser image from the quickstart. It builds with the reproducible flags, measures toolchain identity, seals into a unique directory and verifies the receipt before starting the read-only server. It does not alter the authority of `serve`. To reuse current evidence, use the preceding direct command instead; do not rerun the helper unnecessarily.

Open the private launch URL printed in your terminal. The server listens on an ephemeral IPv4 loopback port; it does not open a browser automatically or expose a LAN listener. Keep the URL private. Its random credential is passed in the fragment, removed from the visible URL by the browser and held only in page memory. Reloading loses the credential; reopen the original private launch URL. Stop with Ctrl+C.

The initial views include overview, manuscript sections and bounded text, search, diagnostics, concepts and their recorded relationships, API coverage, dependencies and affected entries, editorial registry, quality, readiness and evidence. Use the navigation, typed status filters, previous/next-page buttons and back-to-previous-view control. Sections show recorded nesting depth and their nearest section ancestor, including when the ancestor is on another page. The skip link and focusable headings support keyboard navigation. Current evidence is not release approval. Missing or stale snapshots suppress projections; generate new evidence separately using the trusted CLI. Refresh in Studio rechecks the recorded run, not the manuscript parser.

## Security boundary

The launch requires explicit all-read permission for a fixed workspace, plan, run and edition. No filesystem paths can be selected through the UI; the only API invokes the shared dispatcher. API requests require exact loopback Host, same Origin, bearer credential and bounded JSON. Embedded static assets contain no workspace data. The UI uses textContent rather than interpreting report text as HTML. CSP blocks external scripts, styles and connections. No file serving, writes, renderer, parser, shell command, remote network interface or publication operation exists in Studio.

One concurrent query is allowed, with cooperative 30-second deadline, core request/response limits and HTTP timeouts. This is a trusted local-workspace interface, not protection against other privileged local processes or hostile concurrent writers. The launch credential is sensitive; do not paste it into issues or logs. The UI shows last-read evidence, not continuous monitoring; refresh before relying on it.

Native handler tests cover origin/host authorization, path traversal, request limits, service parity and stale withholding. CI starts the actual loopback server against the public quickstart. The public publishing rehearsal also launches the real Studio in Chrome using the already locked Puppeteer dependency of the publishing fixture (test-only). It exercises overview, two sections, concept relationships, coverage, diagnostics, readiness and stale withholding, and captures screenshots without the launch credential. Its results must pass before acceptance. Fuller keyboard/accessibility review and large-book latency/memory measurements remain outstanding. See the [Studio roadmap](../studio-roadmap.md) and [A0 acceptance](../a0-acceptance.md).

The page-size selector is limited to 1, 10, 25 or 50 records. Page navigation and previous-view navigation requery evidence rather than retaining old rendered data. The large-publication baseline uses `go test ./internal/service -run '^$' -bench '^BenchmarkLargeInspection$' -benchtime=3x -benchmem` on a 5,000-section / 20,000-node synthetic sealed snapshot. It reports service time and allocations, not browser heap or peak RSS. Browser acceptance additionally exercises keyboard navigation, pagination, filtering and a narrow viewport.

Additional browser security tests use disposable synthetic sealed runs containing literal script/image markup, missing evidence and malformed semantic snapshots. The shared JSON request decoder rejects duplicate fields, null values and noncanonical field names as well as unknown fields. Neither browser nor transport error output is an authorization mechanism.

See the [real browser captures](demonstrations.md) and [G0/G1 acceptance record](../studio-acceptance.md) for verified revisions and outstanding scope.

## Cross-references and section readiness (ED6)

Two views expose the editorial engineering projections through the same shared services as `inspect` and the MCP adapter:

- **Cross-references** shows target counts by class (resolved, pending, unresolved) and unused declarations, any declared owner groups, and one record per target with its class, event and source counts, declared owner and where it is defined. Each recorded source links to its section. Filter by an exact target ID.
- **Section readiness** shows each source's state (recorded, not-run, inconsistent, or a registry state such as policy-off), blocker totals, and one record per section with coverage, claims, findings, diagnostics and pending references counted separately. Acceptance is always `not-recorded`, and there is no score. Each blocker links to the view that explains it (API declaration, editorial registry, diagnostics or the reference). Unattributed rows, book-level facts and the receipt's quality stages follow the sections. Filter by an exact section anchor.

[Section readiness](../../assets/screenshots/book/section-readiness.png) and [Cross-references](../../assets/screenshots/book/references.png) captures of the author's own manuscript, shown with permission, are in the README gallery.

When the receipt includes a sealed review report (ED5), each section also shows its recorded review state and the latest review per role, and a "Recorded reviews (not acceptance or approval)" panel lists sections by state plus reopened and carried-forward findings. A fresh review is shown as a neutral fact, never as approval.

Stale, missing and unavailable evidence suppress both views, with the evidence badge in red, as for every other view. Baseline comparison of references remains a CLI command, because it needs a local report path and Studio accepts none.

## Interactive inspection (G1 verified preview)

Concept relationship rows show a directed prerequisite-to-dependent connection and allow either endpoint to be inspected. Definition, diagnostic and coverage references can resolve an exact recorded anchor to an enclosing section under the displayed receipt. Missing, duplicate or non-section references do not guess a target; inline-only anchors are not resolved by this initial operation. Search results with a recorded block anchor can use the same drill-down. This view shows one bounded page of edges, not a complete graph or inferred transitive closure.

G1 also exposes bounded recorded print-index rows, named PDF destinations, and side-by-side light/dark page dimensions and extracted-text digests. These views require `pdf-light.json`, `pdf-dark.json`, `edition-comparison.json`, and corresponding sealed `light/book.pdf` / `dark/book.pdf` artifacts as appropriate. Each report's recorded PDF digest must match the exact receipt's artifact digest. Physical page numbers and printed labels are distinct. No raw PDF bytes are served. The raster preview below supplies passive, precomputed page images. Missing reports or unrecorded PDFs are unavailable, not empty successful verification. Edition comparison is not visual or accessibility certification.

G1 dependency relationships list recorded entry-to-input edges plus separate global exact/prefix rules. An entry-to-input edge is not a direct include hierarchy. The API declaration search is literal and case-insensitive over IDs, names and signatures and preserves recorded scope (language, library, version, target), disposition and review evidence. Both new operations are paginated and share the CLI/MCP contracts.

### Passive raster page preview

The publishing example generates light/dark PNG pages from the final PDFs during the trusted verification run, using its measured Poppler installation. Each edition has a sealed `preview.json` with the PDF SHA-256 and page count, plus `preview/page-N.png` files. The reader validates the recorded PDF report and manifest identity against the receipt, validates the exact sealed PNG bytes and rechecks freshness before returning either one page or a light/dark pair. This is trust in the operator's recorded generation process, not an independent proof that an arbitrary raster represents a PDF.

Studio can navigate from printed-index destinations and physical PDF destinations to a page image, or open a side-by-side pair from the edition comparison. The query requires the displayed receipt, a fixed light/dark/both selector and a physical page number; one image is capped at 1 MiB and 1,600 pixels per dimension. The UI inserts only PNG data images under a restrictive CSP, never an embedded PDF or arbitrary HTML. No file server, live rendering, PDF scripting or external image requests are needed. Missing rasters are unavailable, changed evidence withholds the entire pair. Images are not a text-accessible PDF substitute or approved visual baseline. Raster preview has its own read capability; the optional MCP tool catalog does not expose image bytes. The existing CLI can inspect the bounded base64 JSON projection.


## Native knowledge graph (K7 candidate)

The Knowledge graph view uses the same receipt-bound dispatcher as CLI and MCP. Start with the graph overview, browse canonical typed node labels ten at a time, and explore an incoming, outgoing or bidirectional neighborhood. The initial accessible adjacency visualization shows directed source and target buttons, relationship predicates, evidence references, visited nodes and discovery depths; it is not an unrestricted force-directed layout. The user can filter a relationship and navigate to either endpoint; file nodes offer configured impact inspection. Each walk is limited to 20 nodes, 40 edges, two hops and 256 KiB of serialized graph response. The receipt and graph digests bind every continuation. Missing/stale evidence clears data; no browser-side graph cache or arbitrary file access. Browser acceptance now exercises paging, traversal, filter, narrow viewport and stale suppression on the actual sealed public publication. Acceptance pending.


## Knowledge Atlas (K7.1 candidate)

Open the atlas from Knowledge graph. It displays the recorded concept-only prerequisite subgraph using native SVG, deterministic layers, ink/paper editorial themes and keyboard-selectable concept nodes. Selection reopens the receipt-bound neighborhood inspector. Presentation mode hides workspace chrome; the graph itself retains visible counts, partial-projection status and unordered-node warning. The initial view selects the first 32 canonical concept labels and up to 128 prerequisite edges with both endpoints present, capped at 1 MiB; it does not infer unrecorded relations or equate visual layers with manuscript order. Larger graphs may need focused exploration. The atlas currently lives in Studio via the shared dispatcher; no additional MCP tool, image export or frontend dependency. Dedicated radial, pedagogical, pan/zoom and SVG/PNG export work remains planned. Browser captures are pending acceptance.


### Atlas interaction (K7.2 candidate)

When a publication has more concepts than the 32-node bound, the default projection selects connected concepts first: components with the most prerequisite relationships, each walked from its best-connected concept, then isolated concepts in canonical order. **Focus any concept** re-projects the Atlas around any recorded concept, including one outside the default selection, showing its nearest prerequisite relationships within the same bounds; **Show default projection** returns. Search filters displayed concept labels, including the currently selected label. Selecting a node by pointer, keyboard or selector retains the atlas and highlights upstream prerequisites or downstream dependents using only returned edges. Counts are local to the displayed graph; cycles are visited once. A separate Inspect selected concept action invokes the receipt-bound neighborhood service. Fit/125%/175%/250% zoom, scrollable focusable canvas and centering support larger layouts. Theme and presentation mode remain available; selected paths use restrained violet/teal. No claim of global search or full transitive closure on truncated inputs. Browser checks pending.


### Knowledge Constellation (K7.3 candidate)

The radial focus switches between the same recorded atlas and the selected concept's reachable neighborhood. Prerequisites sit on a left arc, dependents on a right arc, and mutually reachable nodes occupy a separate cycle group. Directed edges are only actual recorded prerequisite relations between visible nodes. The focus omits unrelated nodes and caps each side at eight labels and the cycle group at four; visible limited-focus warnings distinguish truncation. Selecting a node re-centers the view; keyboard navigation and theme/presentation controls are shared. Counts describe the already bounded atlas, not the full publication. The synthetic 12-concept fixture is sealed and concept analysis is produced by the actual CLI; its screenshots are demonstrations, not a real manuscript or benchmark. Browser acceptance pending.

### Pedagogical Map (K7.4 candidate)

Teaching order compares unique explicit definition-marker block positions against recorded prerequisite edges. A marker must agree with the declared anchor and have one projected observation. Duplicate, absent or mismatched markers are not assigned positions. Prerequisites at the same or a later block are marked not earlier; missing positions make the relation unknown. Unknown relations are counted rather than drawn. Layout uses block order, not inferred chapter order or absolute source lines. Counts refer only to the bounded Atlas; this is not a replacement for concept findings, which also cover usage events. SVG shares themes, selection and presentation mode. Native reversed-order and missing-marker tests plus real-browser checks added; acceptance pending.

Teaching-order layout refinement: edges use dedicated orthogonal routing lanes above the concept cards and side ports outside the text area. Block labels sit below the card group and timeline. Browser acceptance samples the actual SVG paths against all visible text bounds for the small and branching fixtures; the larger teaching-order composition is captured in presentation mode. Pending acceptance; dense graphs can still have overlapping edge segments, so this is not a general crossing-minimization guarantee.

Compact routing refinement: the layered atlas centers a fixed-pitch node cluster rather than spreading a small graph to the viewport edges. The teaching-order view similarly uses compact columns and direct gutter-crossing arrows for adjacent definitions; only edges skipping columns or within one column require overhead routing. Browser acceptance checks a neighboring-definition arrow is at most 60 SVG units long in addition to the earlier text-intersection checks. This is not a general shortest-path or crossing-minimization solver; distant relationships still need longer routes.

### Standalone graph exports (K7.5 candidate)

Export SVG/PNG creates a browser download of the active Atlas, Constellation or Pedagogical Map, including theme, selection, counts, limits, warnings and a short receipt identifier. Before export the exact receipt and graph digest are rechecked; stale or unavailable evidence refuses the download and clears the rendered graph. SVG is reconstructed from a passive element and attribute allowlist with resolved presentation attributes and local marker references. It does not include scripts, launch credentials, external stylesheets or embedded fonts. The vector file includes full receipt/graph digests in metadata; PNG rasterizes the same standalone SVG at up to 2×, with a 4096-pixel dimension and 12-megapixel budget. No server filesystem writes, extra HTTP routes, CSP relaxation or frontend runtime dependency. Fonts are system fallbacks and may differ across viewers. Browser download and stale refusal acceptance pending.

Visual review of actual acceptance artifact 15772069790 (run 47201970577): short adjacent routes and both exports passed browser acceptance. Sparse diagrams now reduce unused vertical space, and faded nodes retain more contrast. Large teaching-order graphs remain wide; use zoom or standalone SVG rather than treating a fit-to-window raster as universally legible. These refinements require their own acceptance.


## Optional Linux parser job supervision (G2 candidate)

Normal `serve` still opens inspection only. For an already initialized filesystem operator store with a reviewed local Docker image and the same root, entry and input allowlist, create a private trusted JSON binding outside the manuscript:

```json
{"schema_version":1,"store":"/absolute/private/jobs","image_id":"sha256:PINNED_IMAGE_ID","entry":"book.adoc","inputs":["book.adoc"]}
```

Add `--job-binding /absolute/private/binding.json --allow-jobs supervise` to the existing serve invocation. This opts into all four parser job grants on one live owner. No implicit initialization or alternate backend/provider selection. The terminal prints the private job credential separately; open Job supervision and paste it. The inspection URL alone cannot authorize job requests. Credentials remain in page memory. Prepare captures the exact current input fingerprint and a new retry key; Submit is explicit. An uncertain response preserves the prepared envelope for exact retry. Refresh reads committed state; cancellation is a request, not a guarantee of cleanup. Quarantine requires operator attention. Ctrl+C closes the listener and drains the owner. Parser receipts do not create or update publication evidence. This launcher/UI candidate is not accepted yet; Linux real-owner, browser and shutdown testing remain required.
