package units

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// MergeReport records how the units' structure trees were merged.
type MergeReport struct {
	Elements             int `json:"elements"`
	RemovedElements      int `json:"removed_elements"`
	DroppedMarkedContent int `json:"dropped_marked_content"`
	ParentTreeKeys       int `json:"parent_tree_keys"`
	Units                int `json:"units"`
	// JoinedWrappers counts units whose top-level grouping was joined into
	// the first unit's, as one document has one.
	JoinedWrappers int `json:"joined_wrappers"`
	// JoinSkipped says, per unit, why its top level was not joined.
	JoinSkipped []string `json:"join_skipped,omitempty"`
	// Tops records, per unit, the chain of single-kid groupings from the
	// unit's Document down to the first element with several kids (role and
	// kid count at each level): a diagnostic of the renderer's top-level
	// grouping depth.
	Tops []string `json:"tops,omitempty"`
}

var structRootKeys = map[string]bool{"/Type": true, "/K": true, "/ParentTree": true, "/ParentTreeNextKey": true,
	"/IDTree": true, "/RoleMap": true, "/ClassMap": true}

// dropped marks a reference to a page (or its annotations) that assembly drops.
type droppedRef struct{}

var dropped = droppedRef{}

func treeItems(g *graph, node any, key string) [][2]any {
	n := g.getDict(node)
	var out [][2]any
	if flat := g.getList(n[key]); flat != nil {
		for i := 0; i+1 < len(flat); i += 2 {
			out = append(out, [2]any{flat[i], flat[i+1]})
		}
	}
	for _, kid := range g.getList(n["/Kids"]) {
		out = append(out, treeItems(g, kid, key)...)
	}
	return out
}

// elementKids returns an element's /K items: one item, an array or an indirect array.
func elementKids(objects map[string]any, element dict) []any {
	items := element["/K"]
	if s, ok := items.(string); ok && isRef(s) {
		if entry, ok := objects["obj:"+s].(dict); ok {
			if arr, ok := entry["value"].([]any); ok {
				items = arr
			}
		}
	}
	if arr, ok := items.([]any); ok {
		return arr
	}
	if items == nil {
		return nil
	}
	return []any{items}
}

func isElement(objects map[string]any, item any) bool {
	if s, ok := item.(string); ok && isRef(s) {
		entry, _ := objects["obj:"+s].(dict)
		item = entry["value"]
	}
	d, ok := item.(dict)
	if !ok || d["/S"] == nil {
		return false
	}
	t, has := d["/Type"]
	return !has || t == "/StructElem"
}

func prefixedID(v any, prefix string) (string, error) {
	s, ok := v.(string)
	if !ok || !strings.HasPrefix(s, "u:") {
		return "", fmt.Errorf("unsupported structure element ID %v", v)
	}
	return "u:" + prefix + s[2:], nil
}

// mergeStructure rebuilds one structure tree for the assembled pages: one
// Document element holding every unit's top-level elements, every element
// copied under a new object number with page and annotation references
// mapped, parent-tree keys offset, per-unit element IDs prefixed, and marked
// content of dropped pages removed. It returns the new objects, the root
// reference, each unit's key offset and a report.
func mergeStructure(units []AssemblyUnit, graphs []*graph, merged *graph, first []int, alloc func() string) (map[string]any, string, []int, *MergeReport, error) {
	objects := map[string]any{}
	rootRef, docRef := alloc(), alloc()
	var top []string
	firstGroup := "" // the first unit's single top-level /NonStruct grouping, if any
	var nums [][2]any
	var ids [][2]any
	var roles map[string]any
	var lang any
	offsets := []int{}
	nextKey := 0
	report := &MergeReport{Units: len(units)}
	for u, unit := range units {
		g := graphs[u]
		root := g.root()
		treeRef, _ := root["/StructTreeRoot"].(string)
		tree := g.getDict(treeRef)
		for k := range tree {
			if !structRootKeys[k] {
				return nil, "", nil, nil, fmt.Errorf("%s: unsupported structure tree entry %s", unit.Document, k)
			}
		}
		maps := map[string]any{"/RoleMap": g.get(tree["/RoleMap"]), "/ClassMap": g.get(tree["/ClassMap"])}
		if roles == nil {
			roles = maps
		} else if fmt.Sprint(roles) != fmt.Sprint(maps) {
			return nil, "", nil, nil, fmt.Errorf("%s: role or class map differs between units", unit.Document)
		}
		pageMap, annotMap, droppedSet := map[string]string{}, map[string]string{}, map[string]bool{}
		for p, ref := range g.pages {
			annots := g.getList(g.getDict(ref)["/Annots"])
			if p < unit.Skip || p >= unit.Skip+unit.Pages {
				droppedSet[ref] = true
				for _, a := range annots {
					if s, ok := a.(string); ok {
						droppedSet[s] = true
					}
				}
				continue
			}
			target := merged.pages[first[u]-1+p-unit.Skip]
			pageMap[ref] = target
			assembled := merged.getList(merged.getDict(target)["/Annots"])
			if len(annots) != len(assembled) {
				return nil, "", nil, nil, fmt.Errorf("%s: page %d annotations differ after concatenation", unit.Document, p+1)
			}
			for k := range annots {
				a, _ := annots[k].(string)
				b, _ := assembled[k].(string)
				annotMap[a] = b
			}
		}
		unitIDs := map[string]bool{}
		if tree["/IDTree"] != nil {
			for _, kv := range treeItems(g, tree["/IDTree"], "/Names") {
				if s, ok := kv[0].(string); ok {
					unitIDs[s] = true
				}
			}
		}
		prefix := fmt.Sprintf("u%d-", u)
		documentRef, _ := tree["/K"].(string)
		document := g.getDict(documentRef)
		if !isRef(documentRef) || document == nil || document["/S"] != "/Document" {
			return nil, "", nil, nil, fmt.Errorf("%s: structure root is not one Document element", unit.Document)
		}
		unitKids := elementKids(g.objects, document)
		report.Tops = append(report.Tops, unit.Document+": "+topChain(g.objects, document))
		var direct []any
		for _, k := range unitKids {
			if !isElement(g.objects, k) {
				direct = append(direct, k)
			}
		}
		holder := docRef
		if len(direct) > 0 {
			holder = alloc()
		}
		copies := map[string]string{}
		var copyErr error
		var copyValue func(v any, key string) any
		copyValue = func(v any, key string) any {
			if s, ok := v.(string); ok && isRef(s) {
				switch {
				case pageMap[s] != "":
					return pageMap[s]
				case annotMap[s] != "":
					return annotMap[s]
				case droppedSet[s]:
					return dropped
				case s == treeRef:
					return rootRef
				case s == documentRef:
					return holder
				}
				if c, ok := copies[s]; ok {
					return c
				}
				entry, _ := g.objects["obj:"+s].(dict)
				val, ok := entry["value"]
				if !ok {
					copyErr = fmt.Errorf("%s: stream %s in the structure tree", unit.Document, s)
					return nil
				}
				copies[s] = alloc()
				objects[copies[s]] = copyValue(val, "")
				return copies[s]
			}
			switch t := v.(type) {
			case dict:
				// In key order, so that new object numbers (and the output)
				// do not depend on map iteration order.
				keys := make([]string, 0, len(t))
				for k := range t {
					keys = append(keys, k)
				}
				sort.Strings(keys)
				out := dict{}
				for _, k := range keys {
					out[k] = copyValue(t[k], k)
				}
				return out
			case []any:
				out := make([]any, len(t))
				for i, x := range t {
					out[i] = copyValue(x, key)
				}
				return out
			case string:
				if (key == "/ID" || key == "/Headers") && unitIDs[t] {
					p, err := prefixedID(t, prefix)
					if err != nil {
						copyErr = err
					}
					return p
				}
			}
			return v
		}
		if u == 0 {
			lang = document["/Lang"]
		}
		before := len(top)
		for _, kid := range unitKids {
			if !isElement(g.objects, kid) {
				if !contains(top, holder) {
					var k []any
					for _, d := range direct {
						k = append(k, copyValue(d, ""))
					}
					element := dict{"/Type": "/StructElem", "/S": "/NonStruct", "/P": docRef, "/K": k}
					if document["/Pg"] != nil {
						element["/Pg"] = copyValue(document["/Pg"], "/Pg")
					}
					objects[holder] = element
					top = append(top, holder)
				}
				continue
			}
			if s, ok := kid.(string); !ok || !isRef(s) {
				ref := alloc() // A direct element becomes indirect so it can be its kids' parent.
				el := copyValue(kid, "").(dict)
				el["/P"] = docRef
				objects[ref] = el
				top = append(top, ref)
				continue
			}
			ref := copyValue(kid, "").(string)
			el := objects[ref].(dict)
			el["/P"] = docRef
			top = append(top, ref)
		}
		// Each unit document wraps its content in one top-level grouping
		// (its body), where the whole edition has one: join every later
		// unit's into the first unit's when they are plain groupings whose
		// kids are all elements.
		added := top[before:]
		switch {
		case len(added) != 1:
			report.JoinSkipped = append(report.JoinSkipped, fmt.Sprintf("%s: %d top-level elements", unit.Document, len(added)))
		case u == 0:
			if el, ok := objects[added[0]].(dict); ok && el["/S"] == "/NonStruct" {
				firstGroup = added[0]
			} else {
				report.JoinSkipped = append(report.JoinSkipped, fmt.Sprintf("%s: top-level element is not a grouping", unit.Document))
			}
		case firstGroup == "":
		default:
			if why := joinGrouping(objects, firstGroup, added[0]); why == "" {
				top = top[:before]
				report.JoinedWrappers++
			} else {
				report.JoinSkipped = append(report.JoinSkipped, unit.Document+": "+why)
			}
		}
		keys := treeItems(g, tree["/ParentTree"], "/Nums")
		gone := map[int]bool{}
		for _, ref := range append(append([]string{}, g.pages[:unit.Skip]...), g.pages[unit.Skip+unit.Pages:]...) {
			if n, ok := number(g.getDict(ref)["/StructParents"]); ok {
				gone[n] = true
			}
		}
		for ref := range droppedSet {
			if n, ok := number(g.getDict(ref)["/StructParent"]); ok {
				gone[n] = true
			}
		}
		maxKey := -1
		for _, kv := range keys {
			n, ok := number(kv[0])
			if !ok {
				return nil, "", nil, nil, fmt.Errorf("%s: malformed parent tree key", unit.Document)
			}
			if n > maxKey {
				maxKey = n
			}
			if !gone[n] {
				nums = append(nums, [2]any{n + nextKey, copyValue(kv[1], "")})
			}
		}
		if tree["/IDTree"] != nil {
			for _, kv := range treeItems(g, tree["/IDTree"], "/Names") {
				p, err := prefixedID(kv[0], prefix)
				if err != nil {
					return nil, "", nil, nil, err
				}
				ids = append(ids, [2]any{p, copyValue(kv[1], "")})
			}
		}
		if copyErr != nil {
			return nil, "", nil, nil, copyErr
		}
		if n, ok := number(g.get(tree["/ParentTreeNextKey"])); ok && n-1 > maxKey {
			maxKey = n - 1
		}
		offsets = append(offsets, nextKey)
		nextKey += maxKey + 1
	}
	removed, droppedMC, err := pruneStructure(objects, &top)
	if err != nil {
		return nil, "", nil, nil, err
	}
	report.RemovedElements, report.DroppedMarkedContent = removed, droppedMC
	for _, v := range objects {
		if d, ok := v.(dict); ok && d["/Type"] == "/StructElem" {
			report.Elements++
		}
	}
	sort.Slice(nums, func(a, b int) bool { x, _ := number(nums[a][0]); y, _ := number(nums[b][0]); return x < y })
	var flat []any
	for _, kv := range nums {
		v := kv[1]
		if arr, ok := v.([]any); ok {
			for i, x := range arr {
				if s, ok := x.(string); ok && isRef(s) && objects[s] == nil {
					arr[i] = nil // An element removed with its dropped page.
				}
			}
		}
		flat = append(flat, kv[0], v)
	}
	treeObj := dict{"/Type": "/StructTreeRoot", "/K": docRef, "/ParentTreeNextKey": nextKey}
	parentRef := alloc()
	objects[parentRef] = dict{"/Type": "/ParentTree", "/Nums": flat}
	treeObj["/ParentTree"] = parentRef
	if len(ids) > 0 {
		sort.Slice(ids, func(a, b int) bool { return ids[a][0].(string) < ids[b][0].(string) })
		var names []any
		for _, kv := range ids {
			names = append(names, kv[0], kv[1])
		}
		idRef := alloc()
		objects[idRef] = dict{"/Names": names}
		treeObj["/IDTree"] = idRef
	}
	for k, v := range roles {
		if v != nil {
			treeObj[k] = v
		}
	}
	objects[rootRef] = treeObj
	topList := make([]any, len(top))
	for i, t := range top {
		topList[i] = t
	}
	doc := dict{"/Type": "/StructElem", "/S": "/Document", "/P": rootRef, "/K": topList}
	if lang != nil {
		doc["/Lang"] = lang
	}
	objects[docRef] = doc
	report.ParentTreeKeys = nextKey
	return objects, rootRef, offsets, report, nil
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// pruneStructure removes references to dropped pages and elements left empty.
func pruneStructure(objects map[string]any, top *[]string) (int, int, error) {
	removed, droppedMC := 0, 0
	for changed := true; changed; {
		changed = false
		refs := make([]string, 0, len(objects))
		for r := range objects {
			refs = append(refs, r)
		}
		sort.Strings(refs)
		for _, ref := range refs {
			el, ok := objects[ref].(dict)
			if !ok || el["/Type"] != "/StructElem" {
				continue
			}
			items := el["/K"]
			list, isList := items.([]any)
			if !isList {
				if items == nil {
					list = nil
				} else {
					list = []any{items}
				}
			}
			pageGone := el["/Pg"] == dropped
			var keep []any
			for _, item := range list {
				switch t := item.(type) {
				case json.Number, int:
					if pageGone {
						droppedMC++
						continue
					}
				case dict:
					if t["/Pg"] == dropped || t["/Obj"] == dropped {
						droppedMC++
						continue
					}
				case string:
					if isRef(t) && objects[t] == nil {
						continue // A removed element.
					}
				}
				keep = append(keep, item)
			}
			if pageGone {
				delete(el, "/Pg")
			}
			if len(keep) == 0 {
				delete(objects, ref)
				removed++
				changed = true
				continue
			}
			if len(keep) != len(list) || pageGone {
				el["/K"] = keep
				changed = true
			}
		}
	}
	var kept []string
	for _, t := range *top {
		if objects[t] != nil {
			kept = append(kept, t)
		}
	}
	*top = kept
	for _, v := range objects {
		if d, ok := v.(dict); ok {
			for k, x := range d {
				if x == dropped {
					return 0, 0, fmt.Errorf("unresolved reference to a dropped page in %s", k)
				}
			}
		}
	}
	return removed, droppedMC, nil
}

// TagReport is the structure-tree check of one PDF.
type TagReport struct {
	Passed        bool           `json:"passed"`
	Tagged        bool           `json:"tagged"`
	Findings      []string       `json:"findings"`
	FindingCount  int            `json:"finding_count"`
	Elements      int            `json:"elements"`
	MarkedContent int            `json:"marked_content"`
	Roles         map[string]int `json:"roles"`
}

var mcidPattern = regexp.MustCompile(`/MCID\s+([0-9]+)`)

// CheckTags requires a marked catalog, every page's marked-content IDs and
// every annotation key to resolve through the parent tree to a reachable
// element, and every element's parent to link back.
func CheckTags(pdf string) (*TagReport, error) { return checkTags(pdf, nil) }

// checkTags is CheckTags with the marked-content check limited to the pages
// (0-based) in pages when pages is not nil: the catalog, the whole
// structure tree, the parent tree and every page's annotations are still
// checked, but only the selected pages' content streams are decoded and
// their marked-content IDs resolved (a draft build's changed pages).
func checkTags(pdf string, pages map[int]bool) (*TagReport, error) {
	args := []string{"--json-stream-data=inline", "--decode-level=generalized"}
	if pages != nil {
		args = []string{"--json-stream-data=none"}
	}
	b, err := qpdfJSON(pdf, args...)
	if err != nil {
		return nil, err
	}
	g, err := parseGraph(b)
	if err != nil {
		return nil, err
	}
	var data struct {
		Pages []struct {
			Object   string   `json:"object"`
			Contents []string `json:"contents"`
		} `json:"pages"`
	}
	if err := json.Unmarshal(b, &data); err != nil {
		return nil, err
	}
	r := &TagReport{Findings: []string{}, Roles: map[string]int{}}
	add := func(format string, args ...any) {
		r.FindingCount++
		if len(r.Findings) < 20 {
			r.Findings = append(r.Findings, fmt.Sprintf(format, args...))
		}
	}
	root := g.root()
	if marked, _ := g.getDict(root["/MarkInfo"])["/Marked"].(bool); !marked {
		add("catalog not marked")
	}
	treeRef, _ := root["/StructTreeRoot"].(string)
	if treeRef == "" {
		add("no structure tree")
		return r, nil
	}
	r.Tagged = true
	tree := g.getDict(treeRef)
	parent := map[int]any{}
	for _, kv := range treeItems(g, tree["/ParentTree"], "/Nums") {
		if n, ok := number(kv[0]); ok {
			parent[n] = kv[1]
		}
	}
	seen := map[string]bool{}
	type pending struct{ ref, expected string }
	todo := []pending{}
	if k, ok := tree["/K"].(string); ok {
		todo = append(todo, pending{k, treeRef})
	}
	for len(todo) > 0 {
		p := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		if seen[p.ref] {
			continue
		}
		seen[p.ref] = true
		el := g.getDict(p.ref)
		r.Elements++
		role, _ := el["/S"].(string)
		r.Roles[role]++
		if el["/P"] != p.expected {
			add("%s: parent link", p.ref)
		}
		for _, item := range elementKids(g.objects, el) {
			s, isString := item.(string)
			switch {
			case isString && isRef(s) && isElement(g.objects, s):
				todo = append(todo, pending{s, p.ref})
			case isElement(g.objects, item):
				add("%s: direct structure element", p.ref)
			}
		}
	}
	streams := g.objects
	if pages != nil {
		var objs []string
		for i, pg := range data.Pages {
			if pages[i] {
				for _, ref := range pg.Contents {
					var n, gen int
					if _, err := fmt.Sscanf(ref, "%d %d R", &n, &gen); err != nil {
						return nil, fmt.Errorf("content stream reference %q", ref)
					}
					objs = append(objs, fmt.Sprintf("--json-object=%d,%d", n, gen))
				}
			}
		}
		streams = map[string]any{}
		if len(objs) > 0 {
			sb, err := qpdfJSON(pdf, append([]string{"--json-stream-data=inline", "--decode-level=generalized"}, objs...)...)
			if err != nil {
				return nil, err
			}
			sg, err := parseGraph(sb)
			if err != nil {
				return nil, err
			}
			streams = sg.objects
		}
	}
	for i, pg := range data.Pages {
		page := g.getDict(pg.Object)
		if pages != nil && !pages[i] {
			// Not a selected page: its annotations only.
			for _, a := range g.getList(page["/Annots"]) {
				annot := g.getDict(a)
				if k, ok := number(annot["/StructParent"]); ok {
					if s, ok := parent[k].(string); !ok || !seen[s] {
						add("page %d: annotation without element", i+1)
					}
				}
			}
			continue
		}
		var text strings.Builder
		for _, ref := range pg.Contents {
			entry, _ := streams["obj:"+ref].(dict)
			stream, _ := entry["stream"].(dict)
			raw, _ := stream["data"].(string)
			decoded, err := base64.StdEncoding.DecodeString(raw)
			if err != nil {
				return nil, err
			}
			text.Write(decoded)
		}
		mcids := mcidPattern.FindAllStringSubmatch(text.String(), -1)
		key, hasKey := number(page["/StructParents"])
		if len(mcids) > 0 && !hasKey {
			add("page %d: marked content without /StructParents", i+1)
			continue
		}
		if len(mcids) > 0 {
			arr, ok := g.get(parent[key]).([]any)
			if !ok {
				add("page %d: no parent tree array", i+1)
				continue
			}
			for _, m := range mcids {
				r.MarkedContent++
				var n int
				fmt.Sscan(m[1], &n)
				var owner any
				if n < len(arr) {
					owner = arr[n]
				}
				if s, ok := owner.(string); !ok || !seen[s] {
					add("page %d: MCID %d has no element", i+1, n)
				}
			}
		}
		for _, a := range g.getList(page["/Annots"]) {
			annot := g.getDict(a)
			if k, ok := number(annot["/StructParent"]); ok {
				if s, ok := parent[k].(string); !ok || !seen[s] {
					add("page %d: annotation without element", i+1)
				}
			}
		}
	}
	r.Passed = r.FindingCount == 0
	return r, nil
}

var markedContent = regexp.MustCompile(`/[A-Za-z][A-Za-z0-9]*\s*<<\s*/MCID\s+[0-9]+\s*>>\s*BDC`)

// Artifacts copies source with every marked-content sequence turned into an
// /Artifact sequence and no structure tree: overlaid folios are pagination
// artifacts of the assembled pages.
func Artifacts(source, out, work string) (int, error) {
	b, err := qpdfJSON(source, "--json-stream-data=inline", "--decode-level=generalized")
	if err != nil {
		return 0, err
	}
	g, err := parseGraph(b)
	if err != nil {
		return 0, err
	}
	var data struct {
		Pages []struct {
			Object   string   `json:"object"`
			Contents []string `json:"contents"`
		} `json:"pages"`
	}
	if err := json.Unmarshal(b, &data); err != nil {
		return 0, err
	}
	changed, count := map[string]any{}, 0
	for _, pg := range data.Pages {
		for _, ref := range pg.Contents {
			entry, _ := g.objects["obj:"+ref].(dict)
			stream, _ := entry["stream"].(dict)
			raw, _ := stream["data"].(string)
			decoded, err := base64.StdEncoding.DecodeString(raw)
			if err != nil {
				return 0, err
			}
			n := len(markedContent.FindAllIndex(decoded, -1))
			count += n
			text := markedContent.ReplaceAll(decoded, []byte("/Artifact BMC"))
			streamDict := dict{}
			if d, ok := stream["dict"].(dict); ok {
				for k, v := range d {
					if k != "/Filter" && k != "/DecodeParms" && k != "/Length" {
						streamDict[k] = v
					}
				}
			}
			changed["obj:"+ref] = dict{"stream": dict{"dict": streamDict, "data": base64.StdEncoding.EncodeToString(text)}}
		}
		page := clone(g.getDict(pg.Object)).(dict)
		delete(page, "/StructParents")
		changed["obj:"+pg.Object] = dict{"value": page}
	}
	root := clone(g.root()).(dict)
	delete(root, "/StructTreeRoot")
	delete(root, "/MarkInfo")
	changed["obj:"+g.rootRef()] = dict{"value": root}
	update := filepath.Join(work, "artifacts.json")
	enc, err := json.Marshal(dict{"qpdf": []any{g.header, changed}})
	if err != nil {
		return 0, err
	}
	if err := os.WriteFile(update, enc, 0o600); err != nil {
		return 0, err
	}
	return count, runQPDF(source, "--update-from-json="+update, out)
}

// Overlay draws page n of sheet over page n of stage for the first pages pages.
func Overlay(stage, sheet string, pages []int, out string) error {
	if len(pages) == 0 {
		return os.Rename(stage, out)
	}
	if err := runQPDF(append(append([]string{stage}, overlayArgs(sheet, pages)...), out)...); err != nil {
		return err
	}
	return checkPDF(out)
}

// overlayArgs are the qpdf options that overlay the sheet's pages onto the
// same pages of the output (none for no pages).
func overlayArgs(sheet string, pages []int) []string {
	if len(pages) == 0 {
		return nil
	}
	ranges := pageRanges(pages)
	return []string{"--overlay", sheet, "--to=" + ranges, "--from=" + ranges, "--"}
}

// joinGrouping moves the kids of the plain /NonStruct grouping ref into the
// grouping into, and removes ref, when ref has no attributes, IDs or marked
// content of its own; it returns why it did not ("" when it did).
func joinGrouping(objects map[string]any, into, ref string) string {
	el, ok := objects[ref].(dict)
	target, ok2 := objects[into].(dict)
	if !ok || !ok2 {
		return "not elements"
	}
	if el["/S"] != "/NonStruct" {
		return fmt.Sprintf("top-level element is %v", el["/S"])
	}
	for k := range el {
		switch k {
		case "/Type", "/S", "/P", "/K", "/Pg":
		default:
			return "grouping has " + k
		}
	}
	asList := func(v any) []any {
		switch t := v.(type) {
		case nil:
			return nil
		case []any:
			return t
		default:
			return []any{t}
		}
	}
	kids := asList(el["/K"])
	for _, k := range kids {
		r, ok := k.(string)
		if !ok || !isRef(r) {
			return fmt.Sprintf("grouping has marked content or a direct kid (%T)", k)
		}
		if _, ok := objects[r].(dict); !ok {
			return "grouping has a kid that is not an element"
		}
	}
	for _, k := range kids {
		objects[k.(string)].(dict)["/P"] = into
	}
	target["/K"] = append(asList(target["/K"]), kids...)
	delete(objects, ref)
	return ""
}

// topChain describes el and, while an element has exactly one kid that is
// an element, that kid: each level's role and kid count.
func topChain(objects map[string]any, el dict) string {
	var parts []string
	for depth := 0; depth < 8; depth++ {
		kids := elementKids(objects, el)
		parts = append(parts, fmt.Sprintf("%v(%d)", el["/S"], len(kids)))
		if len(kids) != 1 || !isElement(objects, kids[0]) {
			break
		}
		next, ok := kids[0].(string)
		if !ok {
			break
		}
		entry, _ := objects["obj:"+next].(dict)
		el, _ = entry["value"].(dict)
		if el == nil {
			break
		}
	}
	return strings.Join(parts, " > ")
}
