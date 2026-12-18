package asciidoc

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const indexBook = `= Field notes
:doctype: book

Front matter about ((Calibration)).

= Part one

[#first]
== First chapter

Record ((Sensor)) and ((Channel)).

[#second]
== Second chapter

Record ((Sensor)) again and ((Gauge)).
`

// convertIndex runs the bundled print-index extension through Asciidoctor.
// It is skipped when Asciidoctor is unavailable, unless the environment
// requires it (as the CI step after Asciidoctor is installed does).
func convertIndex(t *testing.T, source string, attrs ...string) (string, error) {
	t.Helper()
	if _, err := exec.LookPath("asciidoctor"); err != nil {
		if os.Getenv("BOOKTOOL_REQUIRE_ASCIIDOCTOR") == "1" {
			t.Fatal("asciidoctor is required")
		}
		t.Skip("asciidoctor is not installed")
	}
	dir := t.TempDir()
	assets := filepath.Join(dir, "assets")
	if err := ExtractAssets(assets); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "book.adoc"), []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	args := []string{"--failure-level", "ERROR", "-r", filepath.Join(assets, "print_index.rb"), "-b", "html5", "-o", "book.html"}
	for _, a := range attrs {
		args = append(args, "-a", a)
	}
	cmd := exec.Command("asciidoctor", append(args, "book.adoc")...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		return string(out), err
	}
	b, err := os.ReadFile(filepath.Join(dir, "book.html"))
	return string(b), err
}

var anchorID = regexp.MustCompile(`<span id="([^"]+)" class="tbk-index-anchor">`)

func anchors(html string) []string {
	var out []string
	for _, m := range anchorID.FindAllStringSubmatch(html, -1) {
		out = append(out, m[1])
	}
	return out
}

func TestPrintIndexSectionLocalAnchors(t *testing.T) {
	html, err := convertIndex(t, indexBook, "tbk-index-anchors=section")
	if err != nil {
		t.Fatal(err, html)
	}
	want := []string{"tbk-ix-front-1", "tbk-ix-first-1", "tbk-ix-first-2", "tbk-ix-second-1", "tbk-ix-second-2"}
	if got := anchors(html); strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatal(got)
	}
	// Index entries link to the section-local anchors.
	for _, id := range []string{"tbk-ix-first-1", "tbk-ix-second-2"} {
		if !strings.Contains(html, `href="#`+id+`"`) {
			t.Fatal("index entry missing for", id)
		}
	}
	// An added term renames anchors only inside its own section.
	edited, err := convertIndex(t, strings.Replace(indexBook, "Record ((Sensor)) and", "Record ((Probe)), ((Sensor)) and", 1),
		"tbk-index-anchors=section")
	if err != nil {
		t.Fatal(err, edited)
	}
	got := anchors(edited)
	if strings.Join(got, " ") != "tbk-ix-front-1 tbk-ix-first-1 tbk-ix-first-2 tbk-ix-first-3 tbk-ix-second-1 tbk-ix-second-2" {
		t.Fatal(got)
	}
	cut := `<h2 id="second">`
	if html[strings.Index(html, cut):strings.Index(html, `<div class="sect1 tbk-print-index"`)] !=
		edited[strings.Index(edited, cut):strings.Index(edited, `<div class="sect1 tbk-print-index"`)] {
		t.Fatal("an edit in the first chapter changed the second chapter")
	}
}

func TestPrintIndexDefaultAnchorsUnchanged(t *testing.T) {
	html, err := convertIndex(t, indexBook)
	if err != nil {
		t.Fatal(err, html)
	}
	if got := anchors(html); strings.Join(got, " ") !=
		"tbk-index-occurrence-1 tbk-index-occurrence-2 tbk-index-occurrence-3 tbk-index-occurrence-4 tbk-index-occurrence-5" {
		t.Fatal(got)
	}
}

func TestPrintIndexSectionAnchorsFailClosed(t *testing.T) {
	if out, err := convertIndex(t, indexBook, "tbk-index-anchors=random"); err == nil || !strings.Contains(out, "sequence or section") {
		t.Fatal("accepted an unknown anchor mode", out)
	}
	clash := strings.Replace(indexBook, "Record ((Sensor)) again", "[[tbk-ix-second-1]]Record ((Sensor)) again", 1)
	if out, err := convertIndex(t, clash, "tbk-index-anchors=section"); err == nil || !strings.Contains(out, "already in use") {
		t.Fatal("accepted a colliding anchor", out)
	}
	unnamed := strings.Replace(indexBook, ":doctype: book", ":doctype: book\n:sectids!:", 1)
	unnamed = strings.Replace(unnamed, "[#second]\n", "", 1)
	if out, err := convertIndex(t, unnamed, "tbk-index-anchors=section"); err == nil || !strings.Contains(out, "need an ID") {
		t.Fatal("accepted a section without an ID", out)
	}
}
