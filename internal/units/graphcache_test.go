package units

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"testing"
)

// normalized is a PDF in QDF form without its trailer /ID (qpdf derives
// a new one on every write), so two writes of the same document compare
// byte for byte.
func normalized(t *testing.T, pdf string) []byte {
	t.Helper()
	out := pdf + ".qdf"
	if b, err := exec.Command("qpdf", "--qdf", "--static-id", "--object-streams=disable", pdf, out).CombinedOutput(); err != nil {
		t.Fatalf("qpdf: %v %s", err, b)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	return regexp.MustCompile(`/ID \[<[0-9a-f]*><[0-9a-f]*>\]`).ReplaceAll(b, nil)
}

// An assembly from cached unit graphs equals one that read every unit with
// qpdf: same output and same report, but for the cache counters and times.
func TestAssemblyFromCachedGraphsIsIdentical(t *testing.T) {
	requireQPDF(t)
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.pdf"), filepath.Join(dir, "b.pdf")
	unitPDF(t, a, 2, "a.html", 3, 2, "http://localhost:2/vivliostyle/b.html#b0", true)
	unitPDF(t, b, 3, "b.html", 2, 2, "", false)
	units := []AssemblyUnit{{PDF: a, Document: "a.html", Pages: 2}, {PDF: b, Document: "b.html", Pages: 2}}
	run := func(name string) (*AssemblyReport, []byte) {
		work := filepath.Join(dir, name)
		if err := os.Mkdir(work, 0o755); err != nil {
			t.Fatal(err)
		}
		out := filepath.Join(work, "out.pdf")
		r, err := Assemble(units, out, "http://localhost:9/vivliostyle/book.html", work, true)
		if err != nil {
			t.Fatal(err)
		}
		return r, normalized(t, out)
	}
	cold, coldPDF := run("cold")
	if cold.UnitGraphs["read"] != 2 || cold.UnitGraphs["reused"] != 0 {
		t.Fatalf("cold build: %v", cold.UnitGraphs)
	}
	warm, warmPDF := run("warm")
	if warm.UnitGraphs["reused"] != 2 || warm.UnitGraphs["read"] != 0 {
		t.Fatalf("warm build: %v", warm.UnitGraphs)
	}
	if !bytes.Equal(coldPDF, warmPDF) {
		t.Fatal("outputs differ between a cached and an uncached assembly")
	}
	strip := func(r *AssemblyReport) []byte {
		c := *r
		c.UnitGraphs, c.Seconds = nil, nil
		j, _ := json.Marshal(c)
		return j
	}
	if !bytes.Equal(strip(cold), strip(warm)) {
		t.Fatalf("reports differ:\n%s\n%s", strip(cold), strip(warm))
	}
	// A changed PDF, another key or a damaged record reads the PDF again.
	g, hit, err := unitGraph(a)
	if err != nil || !hit {
		t.Fatalf("unchanged unit: hit %v %v", hit, err)
	}
	if err := os.WriteFile(graphPath(a), []byte("{damaged"), 0o644); err != nil {
		t.Fatal(err)
	}
	again, hit, err := unitGraph(a)
	if err != nil || hit || !reflect.DeepEqual(g.pages, again.pages) {
		t.Fatalf("damaged record: hit %v %v", hit, err)
	}
	rec, _ := os.ReadFile(graphPath(a))
	head, body, _ := bytes.Cut(rec, []byte("\n"))
	var k graphKey
	if err := json.Unmarshal(head, &k); err != nil {
		t.Fatal(err)
	}
	k.QPDF += " other"
	h2, _ := json.Marshal(k)
	if err := os.WriteFile(graphPath(a), append(append(h2, '\n'), body...), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, hit, err := unitGraph(a); err != nil || hit {
		t.Fatalf("other qpdf: hit %v %v", hit, err)
	}
	unitPDF(t, a, 2, "a.html", 4, 3, "", true) // a different render at the same path
	if g, hit, err := unitGraph(a); err != nil || hit || len(g.pages) != 4 {
		t.Fatalf("changed PDF: hit %v %v", hit, err)
	}
}
