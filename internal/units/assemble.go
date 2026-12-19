package units

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// AssemblyUnit is one rendered unit: its PDF, the document it renders and
// which pages to keep: Pages pages after Skip leading pages (dropping an end
// sentinel page, or a lead page that made the unit start on a verso).
type AssemblyUnit struct {
	PDF      string
	Document string
	Pages    int
	Skip     int
	// FreeStart lets the unit start on either side (a page break, not a
	// recto break, before it).
	FreeStart bool
	// Targets, when set, holds the measured position of every destination's
	// target (by destination name) in this render; assembly then rewrites
	// each destination's top to the monolithic print's (see views.go). Set
	// for every unit or for none.
	Targets map[string]TargetPosition
}

// AssemblyReport records what assembly rewrote.
type AssemblyReport struct {
	Pages        int            `json:"pages"`
	Starts       []int          `json:"starts"`
	Destinations int            `json:"destinations"`
	Links        map[string]int `json:"links"`
	OutlineItems int            `json:"outline_items"`
	Tagged       bool           `json:"tagged"`
	Structure    *MergeReport   `json:"structure,omitempty"`
	Views        *ViewReport    `json:"views,omitempty"`
	// UnitGraphs counts unit graphs read from the graph cache ("reused")
	// and with qpdf ("read").
	UnitGraphs map[string]int `json:"unit_graphs,omitempty"`
	// Seconds records when each step ended, since the assembly started:
	// unit graphs read, pages concatenated, stage read, structure merged,
	// rewrite prepared, rewrite applied (with any overlay) and checked.
	Seconds map[string]float64 `json:"seconds,omitempty"`
}

// catalogKeys are the catalog entries assembly understands; anything else is refused.
var catalogKeys = map[string]bool{"/Type": true, "/Pages": true, "/Dests": true, "/Outlines": true, "/Lang": true,
	"/MarkInfo": true, "/StructTreeRoot": true, "/ViewerPreferences": true}

// starts are the 1-based physical start pages from kept lengths; every unit
// starts on a recto, so every start must be odd.
func starts(lengths []int, free []bool) ([]int, error) {
	out, page := make([]int, 0, len(lengths)), 1
	for i, n := range lengths {
		if n < 1 {
			return nil, fmt.Errorf("unit without pages")
		}
		if page%2 == 0 && !(i < len(free) && free[i]) {
			return nil, fmt.Errorf("unit would start on verso page %d", page)
		}
		out = append(out, page)
		page += n
	}
	return out, nil
}

type destination struct {
	page int
	view []any
}

// unitDestinations reads the catalog /Dests dictionary: name to page index and view.
func unitDestinations(g *graph) (map[string]destination, error) {
	root := g.root()
	if names := g.getDict(root["/Names"]); names != nil && names["/Dests"] != nil {
		return nil, fmt.Errorf("name-tree destinations are not supported")
	}
	out := map[string]destination{}
	for key, value := range g.getDict(root["/Dests"]) {
		v := g.get(value)
		if d, ok := v.(dict); ok {
			v = g.get(d["/D"])
		}
		arr, ok := v.([]any)
		if !ok || len(arr) == 0 {
			return nil, fmt.Errorf("destination %s is malformed", key)
		}
		ref, _ := arr[0].(string)
		page, ok := g.index[ref]
		if !ok {
			return nil, fmt.Errorf("destination %s is not on a page", key)
		}
		out[strings.TrimPrefix(key, "/")] = destination{page: page, view: arr[1:]}
	}
	return out, nil
}

func runQPDF(args ...string) error {
	out, err := exec.Command("qpdf", args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("qpdf %s: %v %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}

// Assemble concatenates the kept pages of every unit into out and rewrites
// document structure: one /Dests dictionary named as one document at
// documentURL, every link to a unit document and every outline entry
// pointing to it, and (when every unit is tagged) one merged structure tree.
// Every rewrite fails closed.
func Assemble(units []AssemblyUnit, out, documentURL, work string, check bool) (*AssemblyReport, error) {
	return assemble(units, out, documentURL, work, check, nil, nil, "")
}

// assemble is Assemble with extra qpdf options (for example a folio
// overlay) applied in the same pass as the rewrite and, when outline is set,
// a document outline built from it (as the renderer driver builds one from
// the renderer's table of contents), its entries pointing to the anchors'
// destinations. With metadata set, the document language (catalog /Lang)
// and the document information (title, author, subject, keywords) are those
// of that PDF, a render of the edition in the viewer's book mode, as the
// monolithic edition has them.
func assemble(units []AssemblyUnit, out, documentURL, work string, check bool, post []string, outline []OutlineItem,
	metadata string) (*AssemblyReport, error) {
	docs := map[string]bool{}
	for _, u := range units {
		if docs[u.Document] {
			return nil, fmt.Errorf("duplicate unit document %s", u.Document)
		}
		docs[u.Document] = true
	}
	began := time.Now()
	seconds := map[string]float64{}
	step := func(k string) { seconds[k] = time.Since(began).Seconds() }
	graphs := make([]*graph, len(units))
	errs := make([]error, len(units))
	hits := make([]bool, len(units))
	var wg sync.WaitGroup
	for i, u := range units {
		wg.Add(1)
		go func(i int, pdf string) {
			defer wg.Done()
			graphs[i], hits[i], errs[i] = unitGraph(pdf)
		}(i, u.PDF)
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	unitGraphs := map[string]int{"reused": 0, "read": 0}
	for _, h := range hits {
		if h {
			unitGraphs["reused"]++
		} else {
			unitGraphs["read"]++
		}
	}
	step("read_units")
	lengths, free := make([]int, len(units)), make([]bool, len(units))
	for i, u := range units {
		lengths[i], free[i] = u.Pages, u.FreeStart
	}
	first, err := starts(lengths, free)
	if err != nil {
		return nil, err
	}
	tagged := 0
	for i, u := range units {
		g := graphs[i]
		if u.Pages < 1 || u.Skip < 0 || u.Skip+u.Pages > len(g.pages) {
			return nil, fmt.Errorf("%s: cannot keep %d pages after %d", u.Document, u.Pages, u.Skip)
		}
		var unknown []string
		for k := range g.root() {
			if !catalogKeys[k] {
				unknown = append(unknown, k)
			}
		}
		if len(unknown) > 0 {
			sort.Strings(unknown)
			return nil, fmt.Errorf("%s: unsupported catalog entries %v", u.Document, unknown)
		}
		if i > 0 && g.root()["/Outlines"] != nil {
			return nil, fmt.Errorf("only the first unit may carry an outline")
		}
		if g.root()["/StructTreeRoot"] != nil {
			tagged++
		}
	}
	if tagged != 0 && tagged != len(units) {
		return nil, fmt.Errorf("some units are tagged and some are not")
	}

	measured := 0
	for _, u := range units {
		if u.Targets != nil {
			measured++
		}
	}
	if measured != 0 && measured != len(units) {
		return nil, fmt.Errorf("some units have measured destination targets and some do not")
	}
	var views *ViewReport
	papers := make([]float64, len(units))
	if measured > 0 {
		views = &ViewReport{Rule: viewRule}
		for i := range units {
			if papers[i], err = paperHeight(graphs[i]); err != nil {
				return nil, fmt.Errorf("%s: %w", units[i].Document, err)
			}
			views.Paper = max(views.Paper, papers[i])
		}
	}
	anchors, names := map[string]string{}, map[string]destination{}
	for i, u := range units {
		dests, err := unitDestinations(graphs[i])
		if err != nil {
			return nil, fmt.Errorf("%s: %w", u.Document, err)
		}
		var base float32
		if views != nil {
			text, b, err := documentBase(dests)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", u.Document, err)
			}
			if i > 0 && string(text) != views.Base {
				return nil, fmt.Errorf("%s: document destination top %s differs from the first unit's %s", u.Document, text, views.Base)
			}
			views.Base, base = string(text), b
		}
		keys := make([]string, 0, len(dests))
		for k := range dests {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, name := range keys {
			d := dests[name]
			if name == "" {
				if i == 0 {
					names[""] = destination{page: first[0] - 1 + d.page, view: d.view}
				}
				continue
			}
			source, anchor, err := decodeDest(name)
			if err != nil {
				return nil, err
			}
			if documentOf(source) != u.Document {
				return nil, fmt.Errorf("%s: destination for another document: %s", u.Document, name)
			}
			if d.page < u.Skip || d.page >= u.Skip+u.Pages {
				return nil, fmt.Errorf("%s: destination %s on a dropped page", u.Document, anchor)
			}
			if _, dup := anchors[anchor]; dup {
				return nil, fmt.Errorf("anchor %s has destinations in two units", anchor)
			}
			target := encodeDest(documentURL + "#" + anchor)
			anchors[anchor] = target
			page := first[i] - 1 + d.page - u.Skip
			if views != nil {
				if d.view, err = monolithicView(u, name, d, page, base, papers[i], views); err != nil {
					return nil, fmt.Errorf("%s: destination %s: %w", u.Document, anchor, err)
				}
			}
			names[target] = destination{page: page, view: d.view}
		}
	}
	resolve := func(link string) (string, bool, error) {
		doc, frag, _ := strings.Cut(link, "#")
		if !docs[documentOf(doc)] {
			return "", false, nil
		}
		if f, err := url.PathUnescape(frag); err == nil {
			frag = f
		}
		target, ok := anchors[frag]
		if !ok {
			return "", false, fmt.Errorf("link to %s has no destination in its unit", link)
		}
		return target, true, nil
	}

	stage := filepath.Join(work, "stage.pdf")
	args := []string{units[0].PDF, "--pages"}
	for _, u := range units {
		args = append(args, u.PDF, fmt.Sprintf("%d-%d", u.Skip+1, u.Skip+u.Pages))
	}
	if err := runQPDF(append(args, "--", stage)...); err != nil {
		return nil, err
	}
	step("concatenate")
	merged, err := loadGraph(stage)
	if err != nil {
		return nil, err
	}
	step("read_stage")
	total := 0
	for _, n := range lengths {
		total += n
	}
	if len(merged.pages) != total {
		return nil, fmt.Errorf("concatenated page count differs from the kept pages")
	}
	report := &AssemblyReport{Pages: total, Starts: first, Destinations: len(names), Views: views, UnitGraphs: unitGraphs,
		Links: map[string]int{"renamed": 0, "cross_unit": 0, "external": 0}, Tagged: tagged > 0, Seconds: seconds}
	changed := map[string]any{}
	next := merged.maxObject() + 1
	alloc := func() string {
		next++
		return fmt.Sprintf("%d 0 R", next-1)
	}
	put := func(ref string, value any) { changed["obj:"+ref] = dict{"value": value} }
	var offsets []int
	structRoot := ""
	if report.Tagged {
		objects, root, offs, merge, err := mergeStructure(units, graphs, merged, first, alloc)
		if err != nil {
			return nil, err
		}
		for ref, v := range objects {
			put(ref, v)
		}
		offsets, report.Structure, structRoot = offs, merge, root
		step("merge_structure")
	}
	owner := make([]int, 0, total)
	for u, n := range lengths {
		for k := 0; k < n; k++ {
			owner = append(owner, u)
		}
	}
	rekey := func(v any, page int) any {
		n, ok := number(v)
		if !ok {
			return v
		}
		return n + offsets[owner[page]]
	}
	for i, ref := range merged.pages {
		page := clone(merged.getDict(ref)).(dict)
		if report.Tagged && page["/StructParents"] != nil {
			page["/StructParents"] = rekey(page["/StructParents"], i)
		} else {
			delete(page, "/StructParents")
		}
		put(ref, page)
		if _, indirect := page["/Annots"].(string); indirect {
			return nil, fmt.Errorf("indirect annotation arrays are not supported")
		}
		for _, a := range merged.getList(page["/Annots"]) {
			aref, ok := a.(string)
			if !ok || !isRef(aref) {
				return nil, fmt.Errorf("inline annotations are not supported")
			}
			annot := clone(merged.getDict(aref)).(dict)
			if report.Tagged && annot["/StructParent"] != nil {
				annot["/StructParent"] = rekey(annot["/StructParent"], i)
			} else {
				delete(annot, "/StructParent")
			}
			if annot["/Subtype"] == "/Link" {
				_, hasDest := annot["/Dest"]
				_, hasAction := annot["/A"]
				switch {
				case hasDest && hasAction:
					return nil, fmt.Errorf("page %d: link has both a destination and an action", i+1)
				case hasDest:
					d, ok := merged.get(annot["/Dest"]).(string)
					if !ok || !strings.HasPrefix(d, "/") {
						return nil, fmt.Errorf("page %d: unsupported link destination", i+1)
					}
					source, frag, err := decodeDest(d[1:])
					if err != nil {
						return nil, err
					}
					target, inside, err := resolve(source + "#" + frag)
					if err != nil {
						return nil, err
					}
					if !inside {
						return nil, fmt.Errorf("page %d: destination outside the units: %s", i+1, d)
					}
					annot["/Dest"] = "/" + target
					report.Links["renamed"]++
				case hasAction:
					action := merged.getDict(annot["/A"])
					if action["/S"] == "/URI" {
						link, err := pdfText(merged.get(action["/URI"]))
						if err != nil {
							return nil, err
						}
						target, inside, err := resolve(link)
						if err != nil {
							return nil, err
						}
						if inside {
							delete(annot, "/A")
							annot["/Dest"] = "/" + target
							report.Links["cross_unit"]++
						} else {
							report.Links["external"]++
						}
					}
				}
			}
			put(aref, annot)
		}
	}
	root := clone(merged.root()).(dict)
	if report.Tagged {
		root["/StructTreeRoot"] = structRoot
		root["/MarkInfo"] = dict{"/Type": "/MarkInfo", "/Marked": true}
	} else {
		delete(root, "/StructTreeRoot")
		delete(root, "/MarkInfo")
	}
	dests := dict{}
	for name, d := range names {
		dests["/"+name] = append([]any{merged.pages[d.page]}, d.view...)
	}
	destsRef := alloc()
	put(destsRef, dests)
	root["/Dests"] = destsRef
	if root["/Outlines"] != nil {
		var walk func(ref any) error
		walk = func(ref any) error {
			for ref != nil {
				r, ok := ref.(string)
				if !ok {
					return fmt.Errorf("unsupported outline entry")
				}
				item := clone(merged.getDict(r)).(dict)
				if item["/A"] != nil || item["/Dest"] == nil {
					return fmt.Errorf("unsupported outline entry")
				}
				name, _ := merged.get(item["/Dest"]).(string)
				name = strings.TrimPrefix(name, "/")
				anchor := name
				if strings.HasPrefix(name, destPrefix) {
					_, frag, err := decodeDest(name)
					if err != nil {
						return err
					}
					anchor = frag
				} else if a, err := url.PathUnescape(name); err == nil {
					anchor = a
				}
				target, ok := anchors[anchor]
				if !ok {
					return fmt.Errorf("outline entry for unknown anchor %s", anchor)
				}
				item["/Dest"] = "/" + target
				put(r, item)
				report.OutlineItems++
				if item["/First"] != nil {
					if err := walk(item["/First"]); err != nil {
						return err
					}
				}
				ref = item["/Next"]
			}
			return nil
		}
		if err := walk(merged.getDict(root["/Outlines"])["/First"]); err != nil {
			return nil, err
		}
	}
	if len(outline) > 0 {
		if root["/Outlines"] != nil {
			return nil, fmt.Errorf("the first unit carries an outline and one is built from the table of contents")
		}
		target := func(anchor string) (string, error) {
			if t, ok := anchors[anchor]; ok {
				return t, nil
			}
			if a, err := url.PathUnescape(anchor); err == nil {
				if t, ok := anchors[a]; ok {
					return t, nil
				}
			}
			return "", fmt.Errorf("outline entry for %s has no destination", anchor)
		}
		var count func(items []OutlineItem) int
		count = func(items []OutlineItem) int {
			n := len(items)
			for _, it := range items {
				n += count(it.Children)
			}
			return n
		}
		used := map[string]string{} // destination -> the entry that points to it
		var build func(items []OutlineItem, parent string) ([]string, error)
		build = func(items []OutlineItem, parent string) ([]string, error) {
			refs := make([]string, len(items))
			for i := range items {
				refs[i] = alloc()
			}
			for i, it := range items {
				dest, err := target(it.Anchor)
				if err != nil {
					return nil, err
				}
				// Entries map one to one onto the edition's destinations.
				if other, dup := used[dest]; dup {
					return nil, fmt.Errorf("outline entries %q and %q point to the same destination %s", other, it.Title, it.Anchor)
				}
				used[dest] = it.Title
				d := dict{"/Title": "u:" + it.Title, "/Dest": "/" + dest, "/Parent": parent}
				if i > 0 {
					d["/Prev"] = refs[i-1]
				}
				if i+1 < len(items) {
					d["/Next"] = refs[i+1]
				}
				kids, err := build(it.Children, refs[i])
				if err != nil {
					return nil, err
				}
				if len(kids) > 0 {
					d["/First"], d["/Last"], d["/Count"] = kids[0], kids[len(kids)-1], count(it.Children)
				}
				put(refs[i], d)
				report.OutlineItems++
			}
			return refs, nil
		}
		outRef := alloc()
		top, err := build(outline, outRef)
		if err != nil {
			return nil, err
		}
		put(outRef, dict{"/First": top[0], "/Last": top[len(top)-1], "/Count": count(outline)})
		root["/Outlines"] = outRef
	}
	if metadata != "" {
		mg, err := loadGraph(metadata)
		if err != nil {
			return nil, err
		}
		if lang, ok := mg.root()["/Lang"]; ok {
			root["/Lang"] = mg.get(lang)
		} else {
			delete(root, "/Lang")
		}
		infoOf := func(g *graph) (string, dict) {
			trailer, _ := g.objects["trailer"].(dict)
			value, _ := trailer["value"].(dict)
			ref, _ := value["/Info"].(string)
			return ref, g.getDict(ref)
		}
		if ref, info := infoOf(merged); ref != "" && info != nil {
			_, from := infoOf(mg)
			updated := clone(info).(dict)
			for _, k := range []string{"/Title", "/Author", "/Subject", "/Keywords"} {
				if v, ok := from[k]; ok {
					updated[k] = mg.get(v)
				} else {
					delete(updated, k)
				}
			}
			put(ref, updated)
		}
	}
	put(merged.rootRef(), root)
	update := filepath.Join(work, "assemble.json")
	step("prepare_rewrite")
	b, err := json.Marshal(dict{"qpdf": []any{merged.header, changed}})
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(update, b, 0o600); err != nil {
		return nil, err
	}
	if err := runQPDF(append(append([]string{stage, "--update-from-json=" + update}, post...), out)...); err != nil {
		return nil, err
	}
	step("apply_rewrite")
	if check {
		if err := checkPDF(out); err != nil {
			return nil, err
		}
		step("check")
	}
	return report, nil
}

// checkPDF runs qpdf --check; exit status 3 means warnings only.
func checkPDF(pdf string) error {
	err := exec.Command("qpdf", "--check", pdf).Run()
	if ee, ok := err.(*exec.ExitError); ok && ee.ExitCode() == 3 {
		return nil
	}
	if err != nil {
		return fmt.Errorf("qpdf --check %s: %w", pdf, err)
	}
	return nil
}
