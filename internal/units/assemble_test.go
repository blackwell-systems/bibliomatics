package units

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func requireQPDF(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("qpdf"); err != nil {
		t.Skip("qpdf is required")
	}
}

// writePDF writes a small classic PDF from object bodies (object n is bodies[n-1]).
func writePDF(t *testing.T, path string, bodies []string, root int) {
	t.Helper()
	var b strings.Builder
	b.WriteString("%PDF-1.7\n")
	offsets := []int{}
	for i, body := range bodies {
		offsets = append(offsets, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, body)
	}
	start := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(bodies)+1)
	for _, o := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root %d 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(bodies)+1, root, start)
	if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
}

func dest(port int, doc, anchor string) string {
	return encodeDest(fmt.Sprintf("http://localhost:%d/vivliostyle/%s#%s", port, doc, anchor))
}

// unitPDF builds a tagged unit: one paragraph per page owning MCID 0, page
// "n" has destination <letter><n> for kept pages, an optional URI link on the
// first page with a Link element, and (direct) marked content owned by the
// Document element itself.
func unitPDF(t *testing.T, path string, port int, document string, pages, keep int, link string, direct bool) {
	t.Helper()
	var bodies []string
	add := func(s string) int { bodies = append(bodies, s); return len(bodies) }
	set := func(n int, s string) { bodies[n-1] = s }
	catalog, tree, sroot, doc := add(""), add(""), add(""), add("")
	var kids, elems []int
	type num struct {
		key int
		val string
	}
	var nums []num
	for n := 0; n < pages; n++ {
		ops := fmt.Sprintf("/P <</MCID 0 >>BDC BT /F1 9 Tf (p%d) Tj ET EMC", n)
		if direct && n == 0 {
			ops += " /NonStruct <</MCID 1 >>BDC BT /F1 9 Tf (d) Tj ET EMC"
		}
		content := add(fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(ops), ops))
		page := add("")
		extraID := ""
		if n == 0 {
			extraID = " /ID (node1)"
		}
		elem := add(fmt.Sprintf("<< /Type /StructElem /S /P /P %d 0 R /Pg %d 0 R /K 0%s >>", doc, page, extraID))
		elems = append(elems, elem)
		annot := ""
		if link != "" && n == 0 {
			a := add(fmt.Sprintf("<< /Type /Annot /Subtype /Link /Rect [0 0 9 9] /StructParent %d /A << /S /URI /URI (%s) >> >>", pages, link))
			le := add(fmt.Sprintf("<< /Type /StructElem /S /Link /P %d 0 R /K [<< /Type /OBJR /Obj %d 0 R /Pg %d 0 R >>] >>", doc, a, page))
			elems = append(elems, le)
			nums = append(nums, num{pages, fmt.Sprintf("%d 0 R", le)})
			annot = fmt.Sprintf(" /Annots [%d 0 R]", a)
		}
		set(page, fmt.Sprintf("<< /Type /Page /Parent %d 0 R /MediaBox [0 0 100 100] /Resources << >> /Contents %d 0 R /StructParents %d%s >>",
			tree, content, n, annot))
		kids = append(kids, page)
		arr := fmt.Sprintf("[%d 0 R]", elem)
		if direct && n == 0 {
			arr = fmt.Sprintf("[%d 0 R %d 0 R]", elem, doc)
		}
		nums = append(nums, num{n, arr})
	}
	var flat []string
	for _, x := range nums {
		flat = append(flat, fmt.Sprintf("%d %s", x.key, x.val))
	}
	parent := add("<< /Nums [" + strings.Join(flat, " ") + "] >>")
	ids := add(fmt.Sprintf("<< /Names [(node1) %d 0 R] >>", elems[0]))
	var elemRefs []string
	for _, e := range elems {
		elemRefs = append(elemRefs, fmt.Sprintf("%d 0 R", e))
	}
	docKids := strings.Join(elemRefs, " ")
	pg := ""
	if direct {
		docKids += " 1"
		pg = fmt.Sprintf(" /Pg %d 0 R", kids[0])
	}
	set(doc, fmt.Sprintf("<< /Type /StructElem /S /Document /P %d 0 R /K [%s]%s >>", sroot, docKids, pg))
	set(sroot, fmt.Sprintf("<< /Type /StructTreeRoot /K %d 0 R /ParentTree %d 0 R /ParentTreeNextKey %d /IDTree %d 0 R >>",
		doc, parent, len(nums), ids))
	var dests []string
	for n := 0; n < keep; n++ {
		dests = append(dests, fmt.Sprintf("/%s [%d 0 R /XYZ 0 100 0]", dest(port, document, fmt.Sprintf("%c%d", document[0], n)), kids[n]))
	}
	destsObj := add("<< " + strings.Join(dests, " ") + " >>")
	var kidRefs []string
	for _, k := range kids {
		kidRefs = append(kidRefs, fmt.Sprintf("%d 0 R", k))
	}
	set(tree, fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kidRefs, " "), pages))
	set(catalog, fmt.Sprintf("<< /Type /Catalog /Pages %d 0 R /Dests %d 0 R /Lang (en) /MarkInfo << /Marked true >> /StructTreeRoot %d 0 R >>",
		tree, destsObj, sroot))
	writePDF(t, path, bodies, catalog)
}

func TestAssembleKeepsStructureAndLinks(t *testing.T) {
	requireQPDF(t)
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.pdf"), filepath.Join(dir, "b.pdf")
	// Unit a keeps 2 of 3 pages (its sentinel is dropped); unit b keeps both.
	unitPDF(t, a, 2, "a.html", 3, 2, "http://localhost:2/vivliostyle/b.html#b0", true)
	unitPDF(t, b, 3, "b.html", 2, 2, "", false)
	if r, err := CheckTags(a); err != nil || !r.Passed {
		t.Fatal(r, err)
	}
	out := filepath.Join(dir, "out.pdf")
	report, err := Assemble([]AssemblyUnit{{PDF: a, Document: "a.html", Pages: 2}, {PDF: b, Document: "b.html", Pages: 2}}, out, "http://localhost:9/vivliostyle/book.html", dir, true)
	if err != nil {
		t.Fatal(err)
	}
	if report.Pages != 4 || fmt.Sprint(report.Starts) != "[1 3]" || report.Links["cross_unit"] != 1 || !report.Tagged {
		t.Fatal(report)
	}
	if report.Structure.RemovedElements != 1 || report.Structure.DroppedMarkedContent != 1 {
		t.Fatal(report.Structure)
	}
	r, err := CheckTags(out)
	if err != nil || !r.Passed {
		t.Fatal(r, err)
	}
	if fmt.Sprint(r.Roles) != "map[/Document:1 /Link:1 /NonStruct:1 /P:4]" || r.MarkedContent != 5 {
		t.Fatal(r)
	}
	g, err := loadGraph(out)
	if err != nil {
		t.Fatal(err)
	}
	dests, err := unitDestinations(g)
	if err != nil {
		t.Fatal(err)
	}
	if d, ok := dests[dest(9, "book.html", "b1")]; !ok || d.page != 3 {
		t.Fatal(dests)
	}
	keys := map[int]bool{}
	for _, ref := range g.pages {
		n, _ := number(g.getDict(ref)["/StructParents"])
		keys[n] = true
	}
	if len(keys) != 4 {
		t.Fatal("parent-tree keys collide", keys)
	}
	tree := g.getDict(g.root()["/StructTreeRoot"])
	names := g.getList(g.getDict(tree["/IDTree"])["/Names"])
	if fmt.Sprintln(names[0], names[2]) != "u:u0-node1 u:u1-node1\n" {
		t.Fatal(names)
	}
	// The link annotation now points to the book's destination.
	for _, ref := range g.pages[:1] {
		for _, a := range g.getList(g.getDict(ref)["/Annots"]) {
			if g.getDict(a)["/Dest"] != "/"+dest(9, "book.html", "b0") {
				t.Fatal(g.getDict(a))
			}
		}
	}
}

func TestAssembleFailsClosed(t *testing.T) {
	requireQPDF(t)
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.pdf"), filepath.Join(dir, "b.pdf")
	unitPDF(t, a, 2, "a.html", 2, 2, "", false)
	unitPDF(t, b, 3, "b.html", 2, 2, "", false)
	out := filepath.Join(dir, "out.pdf")
	for _, units := range [][]AssemblyUnit{
		{{PDF: a, Document: "a.html", Pages: 1}, {PDF: b, Document: "b.html", Pages: 2}},
		{{PDF: a, Document: "a.html", Pages: 2}, {PDF: a, Document: "a.html", Pages: 2}},
		{{PDF: a, Document: "b.html", Pages: 2}, {PDF: b, Document: "a.html", Pages: 2}},
	} {
		if _, err := Assemble(units, out, "http://localhost:9/vivliostyle/book.html", dir, true); err == nil {
			t.Fatal("accepted", units)
		}
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatal("wrote output after a refusal")
	}
}

func TestArtifactsAndOverlay(t *testing.T) {
	requireQPDF(t)
	dir := t.TempDir()
	sheet, art, book, out := filepath.Join(dir, "sheet.pdf"), filepath.Join(dir, "art.pdf"), filepath.Join(dir, "book.pdf"), filepath.Join(dir, "out.pdf")
	unitPDF(t, sheet, 2, "s.html", 3, 1, "", false)
	n, err := Artifacts(sheet, art, dir)
	if err != nil || n != 3 {
		t.Fatal(n, err)
	}
	qdf, err := exec.Command("qpdf", "--qdf", "--object-streams=disable", art, "-").Output()
	if err != nil || !strings.Contains(string(qdf), "/Artifact BMC") || strings.Contains(string(qdf), "/MCID") {
		t.Fatal(err)
	}
	unitPDF(t, book, 2, "b.html", 2, 2, "", false)
	if err := Overlay(book, art, []int{1, 2}, out); err != nil {
		t.Fatal(err)
	}
	if r, err := CheckTags(out); err != nil || !r.Passed {
		t.Fatal(r, err)
	}
}

func TestDestinationNames(t *testing.T) {
	if dest(14571, "book.html", "unit-0") != "viv-id-http:003a:002f:002flocalhost:003a14571:002fvivliostyle:002fbook:002ehtml:0023unit-0" {
		t.Fatal(dest(14571, "book.html", "unit-0"))
	}
	doc, frag, err := decodeDest(encodeDest("http://localhost:1/vivliostyle/a b.html#xé\U0001f600"))
	if err != nil || doc != "http://localhost:1/vivliostyle/a b.html" || frag != "xé\U0001f600" || documentOf(doc) != "a b.html" {
		t.Fatal(doc, frag, err)
	}
	if _, _, err := decodeDest("unit-0"); err == nil {
		t.Fatal("decoded a bare name")
	}
}

func TestAssembleDropsALeadPage(t *testing.T) {
	requireQPDF(t)
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.pdf"), filepath.Join(dir, "b.pdf")
	// Unit a keeps 1 page, so b starts on verso page 2: b was rendered behind
	// a lead page (its first of 3 pages), which assembly drops.
	unitPDF(t, a, 2, "a.html", 2, 1, "", false)
	unitPDF(t, b, 3, "b.html", 3, 0, "", false)
	out := filepath.Join(dir, "out.pdf")
	units := []AssemblyUnit{{PDF: a, Document: "a.html", Pages: 1}, {PDF: b, Document: "b.html", Pages: 2, Skip: 1}}
	if _, err := Assemble(units, out, "http://localhost:9/vivliostyle/book.html", dir, true); err == nil {
		t.Fatal("accepted a verso start without FreeStart")
	}
	units[1].FreeStart = true
	report, err := Assemble(units, out, "http://localhost:9/vivliostyle/book.html", dir, true)
	if err != nil {
		t.Fatal(err)
	}
	if report.Pages != 3 || fmt.Sprint(report.Starts) != "[1 2]" {
		t.Fatal(report)
	}
	r, err := CheckTags(out)
	if err != nil || !r.Passed || fmt.Sprint(r.Roles) != "map[/Document:1 /P:3]" {
		t.Fatal(r, err)
	}
	plain := filepath.Join(dir, "plain.pdf")
	if err := runQPDF("--stream-data=uncompress", "--object-streams=disable", out, plain); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(plain)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Count(raw, []byte("(p0) Tj")) != 1 || bytes.Count(raw, []byte("(p1) Tj")) != 1 || bytes.Count(raw, []byte("(p2) Tj")) != 1 {
		t.Fatal("kept pages are not a's first and b's second and third")
	}
	if _, err := starts([]int{1, 2}, nil); err == nil {
		t.Fatal("starts accepted a verso start")
	}
}

func TestJoinGroupingKeepsReadingOrderAndParents(t *testing.T) {
	objects := map[string]any{
		"1 0 R":  dict{"/Type": "/StructElem", "/S": "/NonStruct", "/P": "9 0 R", "/K": []any{"11 0 R", "12 0 R"}},
		"2 0 R":  dict{"/Type": "/StructElem", "/S": "/NonStruct", "/P": "9 0 R", "/K": "21 0 R"},
		"3 0 R":  dict{"/Type": "/StructElem", "/S": "/NonStruct", "/P": "9 0 R", "/K": []any{"31 0 R", "32 0 R"}},
		"4 0 R":  dict{"/Type": "/StructElem", "/S": "/NonStruct", "/P": "9 0 R", "/K": []any{"41 0 R", 3}, "/Pg": "7 0 R"},
		"5 0 R":  dict{"/Type": "/StructElem", "/S": "/NonStruct", "/P": "9 0 R", "/K": "51 0 R", "/ID": "u1-node5"},
		"11 0 R": dict{"/S": "/H1", "/P": "1 0 R"}, "12 0 R": dict{"/S": "/P", "/P": "1 0 R"},
		"21 0 R": dict{"/S": "/H1", "/P": "2 0 R"}, "31 0 R": dict{"/S": "/H1", "/P": "3 0 R"},
		"32 0 R": dict{"/S": "/P", "/P": "3 0 R"}, "41 0 R": dict{"/S": "/P", "/P": "4 0 R"},
		"51 0 R": dict{"/S": "/P", "/P": "5 0 R"},
	}
	if joinGrouping(objects, "1 0 R", "2 0 R") != "" || joinGrouping(objects, "1 0 R", "3 0 R") != "" {
		t.Fatal("did not join plain groupings")
	}
	if got := fmt.Sprint(objects["1 0 R"].(dict)["/K"]); got != "[11 0 R 12 0 R 21 0 R 31 0 R 32 0 R]" {
		t.Fatalf("reading order %s", got)
	}
	for _, k := range []string{"21 0 R", "31 0 R", "32 0 R"} {
		if objects[k].(dict)["/P"] != "1 0 R" {
			t.Fatalf("%s parent %v", k, objects[k].(dict)["/P"])
		}
	}
	if _, ok := objects["2 0 R"]; ok {
		t.Fatal("joined grouping kept")
	}
	// Marked content or an ID of its own keeps a grouping.
	if joinGrouping(objects, "1 0 R", "4 0 R") == "" || joinGrouping(objects, "1 0 R", "5 0 R") == "" {
		t.Fatal("joined a grouping with its own content or ID")
	}
}

func TestJoinGroupingKeepsAnExtraRenderGrouping(t *testing.T) {
	// A unit render can hold all its page groups and asides in one more
	// plain grouping than the edition (a nondeterministic renderer result,
	// not something assembly creates): joining keeps it, so the structure
	// gate sees it, and the merge report's tops record it.
	objects := map[string]any{
		"1 0 R":  dict{"/S": "/NonStruct", "/K": []any{"11 0 R", "12 0 R"}},
		"11 0 R": dict{"/S": "/NonStruct", "/P": "1 0 R", "/K": []any{}},
		"12 0 R": dict{"/S": "/Aside", "/P": "1 0 R"},
		"2 0 R":  dict{"/S": "/NonStruct", "/K": "3 0 R"},
		"3 0 R":  dict{"/S": "/NonStruct", "/P": "2 0 R", "/K": []any{"31 0 R", "32 0 R"}},
		"31 0 R": dict{"/S": "/NonStruct", "/P": "3 0 R", "/K": []any{}},
		"32 0 R": dict{"/S": "/Aside", "/P": "3 0 R"},
	}
	if joinGrouping(objects, "1 0 R", "2 0 R") != "" {
		t.Fatal("not joined")
	}
	if got := fmt.Sprint(objects["1 0 R"].(dict)["/K"]); got != "[11 0 R 12 0 R 3 0 R]" {
		t.Fatal(got)
	}
	if objects["3 0 R"].(dict)["/P"] != "1 0 R" {
		t.Fatal("parent")
	}
}

func TestTopChain(t *testing.T) {
	objects := map[string]any{
		"obj:2 0 R": dict{"value": dict{"/S": "/NonStruct", "/K": "3 0 R"}},
		"obj:3 0 R": dict{"value": dict{"/S": "/NonStruct", "/K": []any{"4 0 R", "5 0 R"}}},
		"obj:4 0 R": dict{"value": dict{"/S": "/H1"}},
		"obj:5 0 R": dict{"value": dict{"/S": "/NonStruct", "/K": []any{json.Number("0")}}},
	}
	doc := dict{"/S": "/Document", "/K": []any{"2 0 R"}}
	if got := topChain(objects, doc); got != "/Document(1) > /NonStruct(1) > /NonStruct(2)" {
		t.Fatal(got)
	}
}

// An outline built from the renderer's table of contents points to the
// edition's destinations, nested and counted as the driver builds one; an
// entry without a destination fails the assembly.
func TestAssembleBuildsTheOutline(t *testing.T) {
	requireQPDF(t)
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.pdf"), filepath.Join(dir, "b.pdf")
	unitPDF(t, a, 2, "a.html", 3, 2, "", false)
	unitPDF(t, b, 3, "b.html", 2, 2, "", false)
	toc := json.RawMessage(`[{"id":"` + dest(5, "toc.html", "a0") + `","title":"Part one","children":[{"id":"` + dest(5, "toc.html", "a1") +
		`","title":"1. First chapter","children":[]}]},{"id":"` + dest(5, "toc.html", "b1") + `","title":"Überblick","children":[]}]`)
	outline, err := outlineFromTOC(toc)
	if err != nil || len(outline) != 2 || outline[0].Children[0].Anchor != "a1" {
		t.Fatal(outline, err)
	}
	units := []AssemblyUnit{{PDF: a, Document: "a.html", Pages: 2}, {PDF: b, Document: "b.html", Pages: 2}}
	out := filepath.Join(dir, "out.pdf")
	report, err := assemble(units, out, "http://localhost:9/vivliostyle/book.html", dir, true, nil, outline, "")
	if err != nil || report.OutlineItems != 3 {
		t.Fatal(report, err)
	}
	g, err := loadGraph(out)
	if err != nil {
		t.Fatal(err)
	}
	root := g.getDict(g.root()["/Outlines"])
	first := g.getDict(root["/First"])
	child := g.getDict(first["/First"])
	last := g.getDict(root["/Last"])
	if n, _ := number(root["/Count"]); n != 3 || first["/Title"] != "u:Part one" || first["/Dest"] != "/"+dest(9, "book.html", "a0") ||
		child["/Title"] != "u:1. First chapter" || child["/Parent"] != root["/First"] || last["/Title"] != "u:Überblick" ||
		last["/Dest"] != "/"+dest(9, "book.html", "b1") || last["/Prev"] != root["/First"] {
		t.Fatal(root, first, child, last)
	}
	if n, _ := number(first["/Count"]); n != 1 {
		t.Fatal(first)
	}
	twice := []OutlineItem{{Title: "One", Anchor: "a0"}, {Title: "Again", Anchor: "a0"}}
	if _, err := assemble(units, filepath.Join(dir, "y.pdf"), "http://localhost:9/vivliostyle/book.html", dir, true, nil, twice, ""); err == nil {
		t.Fatal("assembled two outline entries for one destination")
	}
	missing := []OutlineItem{{Title: "Gone", Anchor: "z9"}}
	if _, err := assemble(units, filepath.Join(dir, "x.pdf"), "http://localhost:9/vivliostyle/book.html", dir, true, nil, missing, ""); err == nil {
		t.Fatal("assembled an outline entry without a destination")
	}
	// The language comes from the book-mode render given as metadata.
	meta := filepath.Join(dir, "meta.pdf")
	writePDF(t, meta, []string{"<< /Type /Catalog /Pages 2 0 R /Lang (en-GB) >>", "<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 10 10] /Resources << >> >>"}, 1)
	if _, err := assemble(units, filepath.Join(dir, "m.pdf"), "http://localhost:9/vivliostyle/book.html", dir, true, nil, outline, meta); err != nil {
		t.Fatal(err)
	}
	if mg, err := loadGraph(filepath.Join(dir, "m.pdf")); err != nil || mg.root()["/Lang"] != "u:en-GB" {
		t.Fatal(err, mg.root())
	}
	if items, err := outlineFromTOC(json.RawMessage("null")); err != nil || items != nil {
		t.Fatal(items, err)
	}
}
