package driver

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

// samplePDF writes a classic cross-reference PDF with n pages, shaped like
// the browser's output (Info with dates, MediaBox on each page).
func samplePDF(n int) []byte {
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")
	offsets := map[int]int{}
	obj := func(num int, body string) {
		offsets[num] = b.Len()
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", num, body)
	}
	kids := []string{}
	for i := 0; i < n; i++ {
		kids = append(kids, fmt.Sprintf("%d 0 R", 10+i))
	}
	obj(1, "<</Type /Catalog /Pages 2 0 R>>")
	obj(2, fmt.Sprintf("<</Type /Pages /Count %d /Kids [%s]>>", n, strings.Join(kids, " ")))
	obj(3, "<</Producer (Skia/PDF m152) /CreationDate (D:20261218000000+00'00') /ModDate (D:20261218000000+00'00')>>")
	obj(4, "<</Length 18>>\nstream\nq 1 0 0 1 0 0 cm Q\nendstream")
	for i := 0; i < n; i++ {
		obj(10+i, "<</Type /Page /Parent 2 0 R /MediaBox [0 0 419.52 595.2] /Resources <<>> /Contents 4 0 R>>")
	}
	xref := b.Len()
	size := 10 + n
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", size)
	for i := 1; i < size; i++ {
		if off, ok := offsets[i]; ok {
			fmt.Fprintf(&b, "%010d 00000 n \n", off)
		} else {
			b.WriteString("0000000000 00000 f \n")
		}
	}
	fmt.Fprintf(&b, "trailer\n<</Size %d /Root 1 0 R /Info 3 0 R>>\nstartxref\n%d\n%%%%EOF\n", size, xref)
	return b.Bytes()
}

func resultFor(pages int) *Result {
	bo, bs := 0.0, 0.0
	sizes := make([]PageSize, pages)
	for i := range sizes {
		sizes[i] = PageSize{Width: 419.5275590551181, Height: 595.2755905511812, BleedInset: &bo, Bleed: &bs}
	}
	meta, _ := json.Marshal(map[string]any{
		"http://purl.org/dc/terms/title":    []map[string]string{{"v": "Field instruments"}},
		"http://purl.org/dc/terms/language": []map[string]string{{"v": "en"}},
	})
	toc, _ := json.Marshal([]map[string]any{
		{"id": "viv-id-a", "title": "Sector 1", "children": []map[string]any{{"id": "viv-id-b", "title": "Instrument 0", "children": []any{}}}},
		{"id": "viv-id-c", "title": "Index (ü)", "children": []any{}},
	})
	return &Result{PageSizes: sizes, Metadata: meta, TOC: toc, CoreVersion: "2.47.2",
		BrowserVersion: "HeadlessChrome/152.0.7977.75", Progression: "ltr"}
}

func TestPostProcess(t *testing.T) {
	raw := samplePDF(4)
	out, err := PostProcess(raw, resultFor(3)) // One more PDF page than page containers.
	if err != nil {
		t.Fatal(err)
	}
	if bytes.HasPrefix(out, raw) || !bytes.Contains(out, []byte("stream\nq 1 0 0 1 0 0 cm Q\nendstream")) {
		t.Fatal("the file was not rewritten with its stream data unchanged")
	}
	if !bytes.Contains(out, []byte("/MediaBox [0 -.07557835 419.52757 595.2]")) {
		t.Fatalf("reals not in single-precision form:\n%s", out)
	}
	d, err := parseDocument(out)
	if err != nil {
		t.Fatal(err)
	}
	root, err := d.dict(d.trailer.vals["Root"])
	if err != nil {
		t.Fatal(err)
	}
	list, err := pageLeaves(d, root)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 3 {
		t.Fatalf("pages after dropping the extra one: %d", len(list))
	}
	tree, _ := d.dict(root.vals["Pages"])
	if tree.vals["Count"] != 3 {
		t.Fatalf("count %v", tree.vals["Count"])
	}
	box := list[0].dict.vals["MediaBox"].(pdfArray)
	x1, _ := number(box[2])
	y0, _ := number(box[1])
	// The sheet is read in single precision, placed in double precision and
	// written in single precision.
	top, height := float64(float32(595.2)), 595.2755905511812
	x0, _ := number(box[0])
	if x0 != 0 || float32(x1) != float32(419.5275590551181) || float32(y0) != float32(top-height) {
		t.Fatalf("MediaBox %v", box)
	}
	if _, ok := list[2].dict.vals["TrimBox"]; !ok {
		t.Fatal("no TrimBox")
	}
	info, _ := d.dict(d.trailer.vals["Info"])
	if string(info.vals["Creator"].(pdfString).raw) != `(Vivliostyle \(Vivliostyle.js 2.47.2; HeadlessChrome/152.0.7977.75\))` {
		t.Fatalf("Creator %s", info.vals["Creator"].(pdfString).raw)
	}
	if string(info.vals["Title"].(pdfString).raw) != "(Field instruments)" || info.vals["Producer"] == nil {
		t.Fatal("Info not merged")
	}
	if string(root.vals["Lang"].(pdfString).raw) != "(en)" {
		t.Fatal("no Lang")
	}
	outline, _ := d.dict(root.vals["Outlines"])
	if outline.vals["Count"] != 3 {
		t.Fatalf("outline count %v", outline.vals["Count"])
	}
	first, _ := d.dict(outline.vals["First"])
	if first.vals["Dest"] != pdfName("viv-id-a") || first.vals["Count"] != 1 {
		t.Fatalf("%v", first.vals)
	}
	last, _ := d.dict(outline.vals["Last"])
	if !strings.HasPrefix(string(last.vals["Title"].(pdfString).raw), "<FEFF") {
		t.Fatal("non-ASCII title not UTF-16")
	}
	if root.vals["Version"] != nil {
		t.Fatal("version raised although the header already allows Lang")
	}
	if qpdf, err := exec.LookPath("qpdf"); err == nil {
		name := filepath.Join(t.TempDir(), "out.pdf")
		if err := os.WriteFile(name, out, 0o644); err != nil {
			t.Fatal(err)
		}
		if b, err := exec.Command(qpdf, "--check", name).CombinedOutput(); err != nil {
			t.Fatalf("qpdf --check: %v\n%s", err, b)
		}
	}
}

func TestPostProcessRefusesOtherShapes(t *testing.T) {
	if _, err := PostProcess([]byte("not a pdf"), resultFor(1)); err == nil {
		t.Fatal("accepted a non-PDF")
	}
	xrefStream := bytes.Replace(samplePDF(1), []byte("\nxref\n"), []byte("\nXREF\n"), 1)
	if _, err := PostProcess(xrefStream, resultFor(1)); err == nil {
		t.Fatal("accepted an unknown cross-reference form")
	}
	// Page counts that do not match leave the boxes as printed.
	out, err := PostProcess(samplePDF(3), resultFor(1))
	if err != nil {
		t.Fatal(err)
	}
	d, _ := parseDocument(out)
	root, _ := d.dict(d.trailer.vals["Root"])
	list, _ := pageLeaves(d, root)
	if len(list) != 3 || list[0].dict.vals["TrimBox"] != nil {
		t.Fatal("boxes applied with mismatched page counts")
	}
}

func TestArgumentsMatchTheCLI(t *testing.T) {
	args := Arguments("/tmp/profile")
	joined := strings.Join(args, " ")
	for _, want := range []string{"--headless=new", "--force-color-profile=srgb", "--export-tagged-pdf",
		"--force-device-scale-factor=1", "--lang=en", "--disable-web-security", "--no-sandbox",
		"--remote-debugging-pipe", "--user-data-dir=/tmp/profile", "PaintHolding", "RenderDocument", "PdfOopif"} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing %s", want)
		}
	}
	if strings.Count(joined, "--disable-features=") != 1 || strings.Contains(joined, "remote-debugging-port") {
		t.Fatal("feature lists not merged or wrong transport")
	}
}

func TestViewerURL(t *testing.T) {
	got := ViewerURL(14571, "/work/run/book.html")
	want := "http://localhost:14571/__vivliostyle-viewer/index.html#src=http://localhost:14571/vivliostyle/book.html&bookMode=true&renderAllPages=true"
	if got != want {
		t.Fatalf("%s\n%s", got, want)
	}
	if got := viewerURL(14571, "/work/run/book.html", false); got != want {
		t.Fatalf("book mode by default: %s", got)
	}
	// A single document, as the CLI's --single-doc: the viewer does not
	// follow the entry's table of contents into other documents.
	single := "http://localhost:14572/__vivliostyle-viewer/index.html#src=http://localhost:14572/vivliostyle/unit%201.html&bookMode=false&renderAllPages=true"
	if got := viewerURL(14572, "/work/run/unit 1.html", true); got != single {
		t.Fatalf("%s\n%s", got, single)
	}
}
