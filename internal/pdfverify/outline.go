package pdfverify

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// OutlineItem is one entry of a PDF's outline (bookmarks): its title, its
// target (the destination's page and view as "page <n> <view>", qpdf
// resolving named destinations; a destination qpdf cannot resolve to a
// page as "name:<name>" or as written) and its children in order.
type OutlineItem struct {
	Title  string        `json:"title"`
	Target string        `json:"target"`
	Kids   []OutlineItem `json:"kids"`
}

// CatalogEvidence records the document catalog entries that shape reading:
// whether the outline, page labels and named destinations (in the name
// tree or the older /Dests dictionary) are present, and the viewer
// preferences and language as written.
type CatalogEvidence struct {
	Outlines          bool   `json:"outlines"`
	PageLabels        bool   `json:"page_labels"`
	NameTreeDests     bool   `json:"name_tree_dests"`
	Dests             bool   `json:"dests"`
	ViewerPreferences string `json:"viewer_preferences"`
	Lang              string `json:"lang"`
}

// ReadingEvidence is the outline and catalog evidence of edition mode.
type ReadingEvidence struct {
	Outline []OutlineItem   `json:"outline"`
	Catalog CatalogEvidence `json:"catalog"`
}

// qpdfJSON runs qpdf --json=2 with arguments and decodes the result.
func qpdfJSON(ctx context.Context, file string, args ...string) (map[string]json.RawMessage, error) {
	data, err := run(ctx, "qpdf", append(append([]string{"--json=2"}, args...), file)...)
	if err != nil {
		return nil, err
	}
	var out map[string]json.RawMessage
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("qpdf JSON: %w", err)
	}
	return out, nil
}

// qpdfObject reads one object (or the trailer) with qpdf.
func qpdfObject(ctx context.Context, file, ref string) (any, error) {
	sel := "trailer"
	key := "trailer"
	if ref != "trailer" {
		f := strings.Fields(ref)
		if len(f) != 3 || f[2] != "R" {
			return nil, fmt.Errorf("not an object reference: %q", ref)
		}
		sel = f[0] + "," + f[1]
		key = "obj:" + ref
	}
	out, err := qpdfJSON(ctx, file, "--json-key=qpdf", "--json-object="+sel)
	if err != nil {
		return nil, err
	}
	var q []json.RawMessage
	if err := json.Unmarshal(out["qpdf"], &q); err != nil || len(q) != 2 {
		return nil, fmt.Errorf("qpdf JSON: unexpected qpdf section")
	}
	var objects map[string]struct {
		Value any `json:"value"`
	}
	if err := json.Unmarshal(q[1], &objects); err != nil {
		return nil, fmt.Errorf("qpdf JSON: %w", err)
	}
	o, ok := objects[key]
	if !ok {
		return nil, fmt.Errorf("qpdf JSON: %s missing", key)
	}
	return o.Value, nil
}

func isRef(v any) (string, bool) {
	s, ok := v.(string)
	return s, ok && strings.HasSuffix(s, " R") && len(strings.Fields(s)) == 3
}

// readingEvidence reads the outline and the catalog entries that matter for
// reading.
func readingEvidence(ctx context.Context, file string) (*ReadingEvidence, error) {
	out, err := qpdfJSON(ctx, file, "--json-key=outlines")
	if err != nil {
		return nil, err
	}
	var raw []qpdfOutline
	if err := json.Unmarshal(out["outlines"], &raw); err != nil {
		return nil, fmt.Errorf("qpdf outlines: %w", err)
	}
	r := &ReadingEvidence{Outline: outlineItems(raw)}
	trailer, err := qpdfObject(ctx, file, "trailer")
	if err != nil {
		return nil, err
	}
	t, _ := trailer.(map[string]any)
	rootRef, ok := isRef(t["/Root"])
	if !ok {
		return nil, fmt.Errorf("the trailer has no /Root reference")
	}
	root, err := qpdfObject(ctx, file, rootRef)
	if err != nil {
		return nil, err
	}
	cat, _ := root.(map[string]any)
	if cat == nil {
		return nil, fmt.Errorf("the catalog is not a dictionary")
	}
	_, r.Catalog.Outlines = cat["/Outlines"]
	_, r.Catalog.PageLabels = cat["/PageLabels"]
	_, r.Catalog.Dests = cat["/Dests"]
	if names, ok := cat["/Names"]; ok {
		if ref, isR := isRef(names); isR {
			if names, err = qpdfObject(ctx, file, ref); err != nil {
				return nil, err
			}
		}
		if d, ok := names.(map[string]any); ok {
			_, r.Catalog.NameTreeDests = d["/Dests"]
		}
	}
	if vp, ok := cat["/ViewerPreferences"]; ok {
		if ref, isR := isRef(vp); isR {
			if vp, err = qpdfObject(ctx, file, ref); err != nil {
				return nil, err
			}
		}
		b, _ := json.Marshal(vp)
		r.Catalog.ViewerPreferences = string(b)
	}
	if lang, ok := cat["/Lang"]; ok {
		b, _ := json.Marshal(lang)
		r.Catalog.Lang = string(b)
	}
	return r, nil
}

type qpdfOutline struct {
	Title string        `json:"title"`
	Dest  any           `json:"dest"`
	Page  int           `json:"destpageposfrom1"`
	Kids  []qpdfOutline `json:"kids"`
}

func outlineItems(raw []qpdfOutline) []OutlineItem {
	out := []OutlineItem{}
	for _, o := range raw {
		item := OutlineItem{Title: o.Title, Kids: outlineItems(o.Kids)}
		switch d := o.Dest.(type) {
		case string:
			item.Target = "name:" + d
		case []any:
			// The page is compared by position; the page object reference
			// differs between files.
			view, _ := json.Marshal(d[min(1, len(d)):])
			item.Target = "page " + strconv.Itoa(o.Page) + " " + string(view)
		case nil:
			if o.Page > 0 {
				item.Target = "page " + strconv.Itoa(o.Page)
			}
		default:
			b, _ := json.Marshal(d)
			item.Target = string(b)
		}
		out = append(out, item)
	}
	return out
}

// compareReading adds a finding for each outline or catalog difference.
func compareReading(a, b *ReadingEvidence, add func(rule string, page int, message string)) {
	ca, cb := a.Catalog, b.Catalog
	for _, k := range []struct {
		name string
		x, y any
	}{
		{"/Outlines", ca.Outlines, cb.Outlines}, {"/PageLabels", ca.PageLabels, cb.PageLabels},
		{"/Names /Dests", ca.NameTreeDests, cb.NameTreeDests}, {"/Dests", ca.Dests, cb.Dests},
		{"/ViewerPreferences", ca.ViewerPreferences, cb.ViewerPreferences}, {"/Lang", ca.Lang, cb.Lang},
	} {
		if k.x != k.y {
			add("catalog", 0, fmt.Sprintf("catalog %s differs: %v against %v", k.name, k.x, k.y))
		}
	}
	findings := 0
	var walk func(x, y []OutlineItem, path string)
	walk = func(x, y []OutlineItem, path string) {
		if findings >= 20 {
			return
		}
		if len(x) != len(y) {
			where := "at the top level"
			if path != "" {
				where = "under " + path
			}
			add("outline", 0, fmt.Sprintf("outline %s has %d entries against %d", where, len(x), len(y)))
			findings++
		}
		for i := 0; i < min(len(x), len(y)); i++ {
			p := strconv.Itoa(i + 1)
			if path != "" {
				p = path + "." + p
			}
			if x[i].Title != y[i].Title {
				add("outline", 0, fmt.Sprintf("outline entry %s title %q against %q", p, x[i].Title, y[i].Title))
				findings++
			}
			if x[i].Target != y[i].Target {
				add("outline", 0, fmt.Sprintf("outline entry %s (%q) target %s against %s", p, x[i].Title, x[i].Target, y[i].Target))
				findings++
			}
			walk(x[i].Kids, y[i].Kids, p)
		}
	}
	walk(a.Outline, b.Outline, "")
}
