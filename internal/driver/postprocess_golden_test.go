package driver

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// The golden tests pin PostProcess's output byte for byte: a synthetic
// corpus of printed PDFs and viewer results covering every branch (page
// tree shapes, inherited and offset media boxes, a dropped trailing page,
// mismatched page counts, rotation and bleed, headers from PDF 1.1 to 1.4,
// absent, direct and indirect /Info and /ViewerPreferences, empty and nested
// tables of contents, metadata with several, empty, non-ASCII and invalid
// values), and one real Chrome for Testing 159 print of
// testdata/postprocess/render-book.html. The expected digests were
// generated once and must only change with an intended output change.

type corpusSize struct {
	w, h   float64
	bo, bs *float64
	orient string
}

type corpusPDF struct {
	version    string
	pages      int
	nested     bool
	inherit    bool
	origin     bool
	info       bool
	prefs      string // "", "direct", "indirect"
	directInfo bool
	boxRef     bool
}

func ptr(v float64) *float64 { return &v }

func (s corpusPDF) build() []byte {
	var b bytes.Buffer
	fmt.Fprintf(&b, "%%PDF-%s\n%%\xe2\xe3\xcf\xd3\n", s.version)
	offsets := map[int]int{}
	obj := func(num int, body string) {
		offsets[num] = b.Len()
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", num, body)
	}
	box := "[0 0 419.52 595.2]"
	if s.origin {
		box = "[10.5 20.25 430.02 615.45]"
	}
	pageBox := " /MediaBox " + box
	if s.boxRef {
		pageBox = " /MediaBox 8 0 R"
	}
	if s.inherit {
		pageBox = ""
	}
	cat := "<</Type /Catalog /Pages 2 0 R"
	switch s.prefs {
	case "direct":
		cat += " /ViewerPreferences <</HideToolbar true>>"
	case "indirect":
		cat += " /ViewerPreferences 7 0 R"
	}
	cat += ">>"
	obj(1, cat)
	first := 20
	var kids []string
	for i := 0; i < s.pages; i++ {
		kids = append(kids, fmt.Sprintf("%d 0 R", first+i))
	}
	parents := make([]int, s.pages)
	if s.nested {
		half := s.pages / 2
		inh := ""
		if s.inherit {
			inh = " /MediaBox " + box
		}
		obj(2, fmt.Sprintf("<</Type /Pages /Count %d /Kids [5 0 R 6 0 R]>>", s.pages))
		obj(5, fmt.Sprintf("<</Type /Pages /Parent 2 0 R /Count %d /Kids [%s]%s>>", half, strings.Join(kids[:half], " "), inh))
		obj(6, fmt.Sprintf("<</Type /Pages /Parent 2 0 R /Count %d /Kids [%s]%s>>", s.pages-half, strings.Join(kids[half:], " "), inh))
		for i := range parents {
			parents[i] = 5
			if i >= half {
				parents[i] = 6
			}
		}
	} else {
		inh := ""
		if s.inherit {
			inh = " /MediaBox " + box
		}
		obj(2, fmt.Sprintf("<</Type /Pages /Count %d /Kids [%s]%s>>", s.pages, strings.Join(kids, " "), inh))
		for i := range parents {
			parents[i] = 2
		}
	}
	if s.info {
		obj(3, "<</Producer (Skia/PDF m152) /CreationDate (D:20261218000000+00'00') /ModDate (D:20261218000000+00'00')>>")
	}
	obj(4, "<</Length 18>>\nstream\nq 1 0 0 1 0 0 cm Q\nendstream")
	if s.prefs == "indirect" {
		obj(7, "<</HideToolbar true /FitWindow false>>")
	}
	if s.boxRef {
		obj(8, box)
	}
	for i := 0; i < s.pages; i++ {
		obj(first+i, fmt.Sprintf("<</Type /Page /Parent %d 0 R%s /Resources <<>> /Contents 4 0 R>>", parents[i], pageBox))
	}
	size := first + s.pages
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", size)
	for i := 1; i < size; i++ {
		if off, ok := offsets[i]; ok {
			fmt.Fprintf(&b, "%010d 00000 n \n", off)
		} else {
			b.WriteString("0000000000 00000 f \n")
		}
	}
	trailer := fmt.Sprintf("<</Size %d /Root 1 0 R", size)
	if s.info {
		trailer += " /Info 3 0 R"
	} else if s.directInfo {
		trailer += " /Info <</Producer (inline)>>"
	}
	trailer += " /ID [<00112233445566778899AABBCCDDEEFF> <00112233445566778899AABBCCDDEEFF>]>>"
	fmt.Fprintf(&b, "trailer\n%s\nstartxref\n%d\n%%%%EOF\n", trailer, xref)
	return b.Bytes()
}

func corpusMetadata(kind string) json.RawMessage {
	const dc, meta = "http://purl.org/dc/terms/", "http://idpf.org/epub/vocab/package/meta/#"
	v := func(s ...string) []map[string]any {
		out := []map[string]any{}
		for _, x := range s {
			out = append(out, map[string]any{"v": x, "o": 0})
		}
		return out
	}
	var m map[string]any
	switch kind {
	case "null":
		return json.RawMessage("null")
	case "none":
		return nil
	case "empty":
		m = map[string]any{}
	case "full":
		m = map[string]any{
			dc + "title":       v("Field (instruments) \\ notes"),
			dc + "creator":     v("A. Writer", "B. Editor", "Ç. Ünïcode"),
			dc + "description": v("About things", "second"),
			dc + "subject":     v("alpha", "beta"),
			dc + "language":    v("en-GB"),
			meta + "created":   v("2026-03-04T05:06:07+02:00"),
		}
	case "emptysubject":
		m = map[string]any{
			dc + "title":   v("Ẅide title 𝄞"),
			dc + "subject": v(),
			meta + "date":  v("2025-12-31"),
		}
	case "nullsubject":
		m = map[string]any{dc + "subject": nil, dc + "creator": v(), meta + "created": v(""), meta + "date": v("2024-02-29T23:59:59.5Z")}
	case "badyear":
		m = map[string]any{meta + "created": v("10000-01-01T00:00:00Z"), dc + "language": v("")}
	case "baddate":
		m = map[string]any{meta + "created": v("yesterday"), meta + "date": v("2020-01-01")}
	case "nonstring":
		m = map[string]any{dc + "title": []map[string]any{{"v": 5}}}
	}
	b, _ := json.Marshal(m)
	return b
}

func corpusTOC(kind string) json.RawMessage {
	type item = map[string]any
	switch kind {
	case "none":
		return nil
	case "null":
		return json.RawMessage("null")
	case "empty":
		return json.RawMessage("[]")
	case "flat":
		b, _ := json.Marshal([]item{{"id": "a", "title": "One", "children": []item{}}})
		return b
	case "deep":
		b, _ := json.Marshal([]item{
			{"id": "viv-id-a", "title": "Sector 1", "children": []item{
				{"id": "viv-id-a1", "title": "Instrument (0)", "children": []item{
					{"id": "viv-id-a1x", "title": "Leaf", "children": []item{}},
					{"id": "viv-id-a1y", "title": "Leaf 2", "children": nil},
				}},
				{"id": "viv-id-a2", "title": "Instrument 1", "children": []item{}},
			}},
			{"id": "viv-id-b", "title": "Index (ü)", "children": []item{}, "state": "closed"},
			{"id": "viv-id-c", "title": "Last", "children": []item{
				{"id": "viv-id-c1", "title": "C1", "children": []item{}},
			}},
		})
		return b
	case "bad":
		return json.RawMessage(`{"x":1}`)
	}
	return nil
}

func corpusSizes(kind string, n int) []corpusSize {
	out := make([]corpusSize, n)
	for i := range out {
		out[i] = corpusSize{w: 419.5275590551181, h: 595.2755905511812, bo: ptr(0), bs: ptr(0)}
		switch kind {
		case "bleed":
			out[i].bo, out[i].bs = ptr(18.75), ptr(6.375)
			out[i].w, out[i].h = 419.5275590551181+2*25.125, 595.2755905511812+2*25.125
		case "mixed":
			switch i % 5 {
			case 0:
				out[i].orient = "rotate-left"
				out[i].bo, out[i].bs = ptr(7.5), ptr(2.25)
			case 1:
				out[i].orient = "rotate-right"
				out[i].w, out[i].h = 500.1, 300.7
			case 2:
				out[i].bo = nil
			case 3:
				out[i].w = 0
			case 4:
				out[i].w, out[i].h = 612, 792
			}
		case "exact":
			out[i].w, out[i].h = 419.52, 595.2
		}
	}
	return out
}

type corpusCase struct {
	name string
	pdf  corpusPDF
	res  func() *Result
}

func corpusCases() []corpusCase {
	var cases []corpusCase
	pdfs := map[string]corpusPDF{
		"plain4":      {version: "1.4", pages: 4, info: true},
		"v12noinfo":   {version: "1.2", pages: 3},
		"v13nested":   {version: "1.3", pages: 6, nested: true, info: true, prefs: "indirect"},
		"inherit":     {version: "1.4", pages: 5, nested: true, inherit: true, origin: true, info: true, prefs: "direct"},
		"origin":      {version: "1.4", pages: 5, origin: true, directInfo: true},
		"boxref":      {version: "1.1", pages: 2, boxRef: true, info: true},
		"inheritflat": {version: "1.4", pages: 3, inherit: true, info: true},
	}
	var pdfNames []string
	for k := range pdfs {
		pdfNames = append(pdfNames, k)
	}
	sort.Strings(pdfNames)
	for _, pn := range pdfNames {
		p := pdfs[pn]
		for _, delta := range []int{0, -1, -2, 1} {
			for _, sk := range []string{"zero", "bleed", "mixed", "exact"} {
				for _, mk := range []string{"none", "null", "empty", "full", "emptysubject", "nullsubject", "badyear", "baddate", "nonstring"} {
					for _, tk := range []string{"none", "null", "empty", "flat", "deep", "bad"} {
						for _, prog := range []string{"ltr", "rtl"} {
							for _, bv := range []string{"", "HeadlessChrome/159.0.8154.112"} {
								// Every metadata and contents variant is
								// combined with the mixed sizes only.
								if sk != "mixed" && (mk != "full" || tk != "deep") && !(mk == "none" && tk == "none") {
									continue
								}
								if bv == "" && (prog == "rtl" || delta != 0) {
									continue
								}
								n := p.pages + delta
								if n < 0 {
									continue
								}
								name := fmt.Sprintf("%s_d%d_%s_%s_%s_%s_%t", pn, delta, sk, mk, tk, prog, bv != "")
								sk, mk, tk, prog, bv := sk, mk, tk, prog, bv
								cases = append(cases, corpusCase{name: name, pdf: p, res: func() *Result {
									return &Result{PageSizes: corpusPageSizes(corpusSizes(sk, n)), Metadata: corpusMetadata(mk), TOC: corpusTOC(tk),
										CoreVersion: "2.47.2", BrowserVersion: bv, Progression: prog}
								}})
							}
						}
					}
				}
			}
		}
	}
	return cases
}

func corpusPageSizes(in []corpusSize) []PageSize {
	out := make([]PageSize, len(in))
	for i, s := range in {
		out[i] = PageSize{Width: s.w, Height: s.h, BleedInset: s.bo, Bleed: s.bs, Rotation: s.orient}
	}
	return out
}

func readGolden(t *testing.T, name string) map[string]string {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", "postprocess", name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	want := map[string]string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, digest, ok := strings.Cut(line, " ")
		if !ok {
			t.Fatalf("bad golden line %q", line)
		}
		want[name] = digest
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return want
}

func TestPostProcessGoldenCorpus(t *testing.T) {
	want := readGolden(t, "golden.txt")
	cases := corpusCases()
	if len(cases) != len(want) {
		t.Fatalf("%d cases, %d golden digests", len(cases), len(want))
	}
	for _, c := range cases {
		expected, ok := want[c.name]
		if !ok {
			t.Fatalf("%s: no golden digest", c.name)
		}
		out, err := PostProcess(c.pdf.build(), c.res())
		got := "error"
		if err == nil {
			sum := sha256.Sum256(out)
			got = hex.EncodeToString(sum[:])[:16]
		}
		if got != expected {
			t.Errorf("%s: output %s, want %s (err %v)", c.name, got, expected, err)
		}
	}
}

func TestPostProcessGoldenRender(t *testing.T) {
	dir := filepath.Join("testdata", "postprocess")
	raw, err := os.ReadFile(filepath.Join(dir, "render-raw.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "render-result.json"))
	if err != nil {
		t.Fatal(err)
	}
	var r Result
	if err := json.Unmarshal(data, &r); err != nil {
		t.Fatal(err)
	}
	if len(r.PageSizes) != 4 || r.PageSizes[2].Rotation != "rotate-left" || r.PageSizes[3].Rotation != "rotate-right" {
		t.Fatalf("unexpected fixture result: %+v", r.PageSizes)
	}
	golden, err := os.ReadFile(filepath.Join(dir, "render-golden.txt"))
	if err != nil {
		t.Fatal(err)
	}
	out, err := PostProcess(raw, &r)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(out)
	if got, want := hex.EncodeToString(sum[:]), strings.TrimSpace(string(golden)); got != want {
		t.Fatalf("output %s, want %s", got, want)
	}
}
