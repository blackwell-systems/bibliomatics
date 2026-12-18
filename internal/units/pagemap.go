package units

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
)

// pageMap is the record kept beside a cached unit render: which of its pages
// print the folio box.
type pageMap struct {
	SchemaVersion int    `json:"schema_version"`
	Folios        []bool `json:"folios"`
	// The selector-impact check's size and cost in this render.
	ImpactLinks  int     `json:"impact_links,omitempty"`
	ImpactRules  int     `json:"impact_rules,omitempty"`
	ImpactMillis float64 `json:"impact_ms,omitempty"`
	// Targets records, for every element the renderer can name as a
	// destination (an id in its viv-id- form), its page (0-based) and its
	// top and left relative to its page, in CSS px at full precision: a
	// diagnostic for destination views (see positionsScript).
	Targets json.RawMessage `json:"targets,omitempty"`
}

func pageMapPath(render string) string { return render + ".pages.json" }

// inspectScript runs after layout: the folio map (folioScript) and the
// selector impact of materialized page references (impactScript).
const inspectScript = `(async () => ({folios: %s, impact: await (%s)(), targets: (%s)()}))()`

// positionsScript lists every element with a viv-id- id inside a page
// container: [id, page index, top, left], relative to the page container
// in unscaled CSS px (the viewer may scale the spread on screen), and
// every page container itself as ["#page", index, top, left, height, width]
// relative to the viewport.
const positionsScript = `() => {
  // Measure under the viewer's print rules for page containers (its
  // @media print block), as Chrome lays them out when it prints: the raw
  // top and left of every target relative to its page container.
  const style = document.createElement("style");
  style.textContent = "[data-vivliostyle-outer-zoom-box],[data-vivliostyle-spread-container]{width:100%!important;height:100%!important}" +
    "[data-vivliostyle-spread-container]{--viv-outputScale:1!important;--viv-devicePixelRatio:1!important;zoom:normal!important;transform:none!important}" +
    "[data-vivliostyle-spread-container] [data-vivliostyle-page-container]{zoom:var(--viv-outputPixelRatio,1);" +
    "transform:matrix(calc(1 / var(--viv-outputPixelRatio,1)),0,5e-324,calc(1 / var(--viv-outputPixelRatio,1)),0,0);" +
    "transform-origin:left top;display:block!important}";
  document.head.appendChild(style);
  const pages = [...document.querySelectorAll("#vivliostyle-viewer-viewport > div > div > div[data-vivliostyle-page-container]")];
  const out = [];
  pages.forEach((p, i) => {
    const pr = p.getBoundingClientRect();
    // Each page container's own box under the print rules (its pitch).
    out.push(["#page", i, pr.top, pr.left, pr.height, pr.width]);
    for (const el of p.querySelectorAll('[id^="viv-id-"]')) {
      const r = el.getBoundingClientRect();
      out.push([el.id, i, r.top - pr.top, r.left - pr.left, r.height, pr.height]);
    }
  });
  style.remove();
  return out;
}`

// impactScript checks that materialized page-reference markup changes no
// selector match beyond its own generated rules: it parses the unit's
// source document and every stylesheet it links (and its style elements),
// records which rules (pseudo-elements stripped) match each link holding the
// markup and every element inside it, removes the markup, and records again.
// Any change on a remaining element, or any rule other than a generated one
// (or one written for ::after) matching the inserted markup, is reported.
const impactScript = `async () => {
  const began = performance.now();
  const src = new URLSearchParams(location.hash.slice(1)).get("src");
  const doc = new DOMParser().parseFromString(await (await fetch(src)).text(), "text/html");
  const inserted = [...doc.querySelectorAll(".tbk-ref-after")];
  if (!inserted.length) return {problems: [], links: 0, rules: 0, ms: performance.now() - began};
  const rules = [];
  const collect = (list) => { for (const r of list) {
    if (r.selectorText !== undefined) rules.push(r.selectorText); else if (r.cssRules) collect(r.cssRules); } };
  for (const link of doc.querySelectorAll('link[rel~="stylesheet"]')) {
    const sheet = new CSSStyleSheet();
    sheet.replaceSync(await (await fetch(new URL(link.getAttribute("href"), src))).text());
    collect(sheet.cssRules);
  }
  for (const style of doc.querySelectorAll("style")) {
    const sheet = new CSSStyleSheet(); sheet.replaceSync(style.textContent); collect(sheet.cssRules);
  }
  const generated = (sel) => /tbk-ref-(after|page)/.test(sel);
  const strip = (sel) => sel.replace(/::?(before|after|marker|first-line|first-letter)\b/g, "");
  const hosts = [...new Set(inserted.map((n) => n.parentElement))];
  const snapshot = () => { const m = new Map(); for (const h of hosts) for (const el of [h, ...h.querySelectorAll("*")])
    m.set(el, rules.map((sel) => { if (generated(sel)) return false; try { return el.matches(strip(sel)); } catch { return null; } }));
    return m; };
  const problems = [];
  const after = snapshot();
  for (const [el, row] of after) if (el.closest(".tbk-ref-after")) row.forEach((hit, i) => {
    if (hit && !/::?after\b/.test(rules[i])) problems.push("rule " + rules[i] + " matches inserted " + el.className); });
  for (const n of inserted) n.remove();
  for (const [el, row] of snapshot()) row.forEach((hit, i) => {
    if (after.get(el)[i] !== hit) problems.push("rule " + rules[i] + " changes on " + el.tagName.toLowerCase() + "." + el.className); });
  return {problems: [...new Set(problems)].slice(0, 5), links: hosts.length, rules: rules.length, ms: performance.now() - began};
}`

// writePageMap stores the folio map a render's inspection returned, and
// refuses the render when materialized page references change a selector
// match (the inspection's impact list).
func writePageMap(render string, inspected json.RawMessage) error {
	var result struct {
		Folios []bool `json:"folios"`
		Impact struct {
			Problems []string `json:"problems"`
			Links    int      `json:"links"`
			Rules    int      `json:"rules"`
			MS       float64  `json:"ms"`
		} `json:"impact"`
		Targets json.RawMessage `json:"targets"`
	}
	if err := json.Unmarshal(inspected, &result); err != nil || len(result.Folios) == 0 {
		return fmt.Errorf("page map: unexpected inspection result %.80s", inspected)
	}
	if len(result.Impact.Problems) > 0 {
		return fmt.Errorf("materialized page references change selector matches: %s", strings.Join(result.Impact.Problems, "; "))
	}
	b, err := json.Marshal(pageMap{SchemaVersion: 1, Folios: result.Folios, ImpactLinks: result.Impact.Links,
		ImpactRules: result.Impact.Rules, ImpactMillis: result.Impact.MS, Targets: result.Targets})
	if err != nil {
		return err
	}
	tmp := pageMapPath(render) + ".partial"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, pageMapPath(render))
}

// readPageMap reads the page map of a cached render.
func readPageMap(render string) (*pageMap, error) {
	b, err := os.ReadFile(pageMapPath(render))
	if err != nil {
		return nil, err
	}
	var m pageMap
	if err := json.Unmarshal(b, &m); err != nil || m.SchemaVersion != 1 || len(m.Folios) == 0 {
		return nil, fmt.Errorf("unreadable page map %s", pageMapPath(render))
	}
	return &m, nil
}

// pageRanges formats sorted 1-based page numbers as a qpdf page range.
func pageRanges(pages []int) string {
	sorted := append([]int(nil), pages...)
	sort.Ints(sorted)
	var parts []string
	for i := 0; i < len(sorted); {
		j := i
		for j+1 < len(sorted) && sorted[j+1] == sorted[j]+1 {
			j++
		}
		if i == j {
			parts = append(parts, strconv.Itoa(sorted[i]))
		} else {
			parts = append(parts, fmt.Sprintf("%d-%d", sorted[i], sorted[j]))
		}
		i = j + 1
	}
	return strings.Join(parts, ",")
}

func tocPath(render string) string { return render + ".toc.json" }

// writeTOC stores the renderer's table of contents beside the outline
// probe's render (null when the document has none).
func writeTOC(render string, toc json.RawMessage) error {
	if len(toc) == 0 {
		toc = json.RawMessage("null")
	}
	tmp := tocPath(render) + ".partial"
	if err := os.WriteFile(tmp, append(append([]byte{}, toc...), '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, tocPath(render))
}

// OutlineItem is one document outline entry: a title and the anchor of its
// destination.
type OutlineItem struct {
	Title    string        `json:"title"`
	Anchor   string        `json:"anchor"`
	Children []OutlineItem `json:"children,omitempty"`
}

// outlineFromTOC turns the renderer's table of contents (items whose id is
// its destination name in the probe document) into outline items by
// anchor; nil when there is none.
func outlineFromTOC(toc json.RawMessage) ([]OutlineItem, error) {
	type item struct {
		ID       string `json:"id"`
		Title    string `json:"title"`
		Children []item `json:"children"`
	}
	var items []item
	if len(toc) == 0 || string(toc) == "null" || string(toc) == "null\n" {
		return nil, nil
	}
	if err := json.Unmarshal(toc, &items); err != nil {
		return nil, fmt.Errorf("table of contents: %w", err)
	}
	var convert func([]item) ([]OutlineItem, error)
	convert = func(in []item) ([]OutlineItem, error) {
		var out []OutlineItem
		for _, it := range in {
			_, anchor, err := decodeDest(it.ID)
			if err != nil {
				return nil, fmt.Errorf("table of contents entry %q: %w", it.Title, err)
			}
			kids, err := convert(it.Children)
			if err != nil {
				return nil, err
			}
			out = append(out, OutlineItem{Title: it.Title, Anchor: anchor, Children: kids})
		}
		return out, nil
	}
	return convert(items)
}
