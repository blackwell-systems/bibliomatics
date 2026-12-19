package asciidoc

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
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
	return convertIndexWith(t, source, nil, nil, attrs...)
}

// convertIndexWith is convertIndex with extra Asciidoctor options (for
// example -s for embedded output) and extra files beside the source.
func convertIndexWith(t *testing.T, source string, options []string, files map[string]string, attrs ...string) (string, error) {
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
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	args := []string{"--failure-level", "ERROR", "-r", filepath.Join(assets, "print_index.rb"), "-b", "html5", "-o", "book.html"}
	args = append(args, options...)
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

const longBook = `= Field notes
:doctype: book

= Part one

[#first]
== First chapter

Record ((Sensor)).

== Calibration of the long range pressure sensor array in the northern sector

Record ((Sensor)) and ((Channel)).
`

// longSection is the ID Asciidoctor generates for the long heading.
const longSection = "_calibration_of_the_long_range_pressure_sensor_array_in_the_northern_sector"

var unsafeName = regexp.MustCompile(`[^-A-Za-z0-9_]`)

func shortened(owner string, budget, k int) string {
	sum := sha256.Sum256([]byte(owner))
	readable := []rune(unsafeName.ReplaceAllString(owner, "_"))[:budget-len("tbk-ix-")-1-8-1-4]
	return fmt.Sprintf("tbk-ix-%s-%s-%d", string(readable), hex.EncodeToString(sum[:])[:8], k)
}

func TestPrintIndexSectionAnchorsFitTheBudget(t *testing.T) {
	html, err := convertIndex(t, longBook, "tbk-index-anchors=section")
	if err != nil {
		t.Fatal(err, html)
	}
	// A short anchor keeps its name; the long section's anchors take the
	// readable prefix and a hash of the full section ID, within 40 bytes.
	want := []string{"tbk-ix-first-1", shortened(longSection, 40, 1), shortened(longSection, 40, 2)}
	got := anchors(html)
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("%v, want %v", got, want)
	}
	for _, id := range got {
		if len(id) > 40 || !strings.Contains(html, `href="#`+id+`"`) {
			t.Fatalf("anchor %s (%d bytes) or its index link", id, len(id))
		}
	}
	// The name depends only on the section ID: an edit elsewhere and a
	// different heading text with the same explicit ID keep it.
	edited := strings.Replace(longBook, "Record ((Sensor)).", "Record ((Probe)), ((Sensor)).", 1)
	edited = strings.Replace(edited, "== Calibration of the long", "[#"+longSection+"]\n== Recalibration of the long", 1)
	html2, err := convertIndex(t, edited, "tbk-index-anchors=section")
	if err != nil {
		t.Fatal(err, html2)
	}
	if got := anchors(html2); got[2] != want[1] || got[3] != want[2] {
		t.Fatalf("edit renamed the long section's anchors: %v", got)
	}
	// A larger budget leaves the long anchors unchanged.
	html3, err := convertIndex(t, longBook, "tbk-index-anchors=section", "tbk-index-anchor-max-bytes=120")
	if err != nil {
		t.Fatal(err, html3)
	}
	if got := anchors(html3); got[1] != "tbk-ix-"+longSection+"-1" {
		t.Fatal(got)
	}
	// A smaller one shortens the readable prefix.
	html4, err := convertIndex(t, longBook, "tbk-index-anchors=section", "tbk-index-anchor-max-bytes=30")
	if err != nil {
		t.Fatal(err, html4)
	}
	if got := anchors(html4); got[1] != shortened(longSection, 30, 1) || len(got[1]) > 30 {
		t.Fatal(got)
	}
	for _, bad := range []string{"tbk-index-anchor-max-bytes=12", "tbk-index-anchor-max-bytes=forty"} {
		if out, err := convertIndex(t, longBook, "tbk-index-anchors=section", bad); err == nil || !strings.Contains(out, "tbk-index-anchor-max-bytes must be") {
			t.Fatal("accepted", bad, out)
		}
	}
}

func TestPrintIndexShortenedAnchorCollisionFails(t *testing.T) {
	// Two section IDs with the same readable prefix whose SHA-256 begins
	// with the same eight hex digits (b2c5250d).
	book := `= Field notes
:doctype: book

[#_calibration_record_for_sensor_array_26716]
== One

Record ((Sensor)).

[#_calibration_record_for_sensor_array_80802]
== Two

Record ((Channel)).
`
	if out, err := convertIndex(t, book, "tbk-index-anchors=section"); err == nil || !strings.Contains(out, "would share the shortened name") {
		t.Fatal("accepted colliding shortened anchors", out)
	}
	// Under a budget that fits both full names, they do not collide.
	if out, err := convertIndex(t, book, "tbk-index-anchors=section", "tbk-index-anchor-max-bytes=60"); err != nil {
		t.Fatal(err, out)
	}
}

// Characters other than letters, digits, - and _ cost five bytes (:xxxx)
// against the budget, and a shortened name replaces them with _.
func TestPrintIndexAnchorBudgetCountsEncodedBytes(t *testing.T) {
	book := `= Field notes
:doctype: book

[[a.b]]
== Dotted

Record ((Sensor)).

[[sensor.array.cal.notes.v2.x]]
== Many dots

Record ((Channel)).

[[überblick_der_kalibrierungen]]
== Overview

Record ((Gauge)).
`
	html, err := convertIndex(t, book, "tbk-index-anchors=section")
	if err != nil {
		t.Fatal(err, html)
	}
	// tbk-ix-a.b-1 is 16 encoded bytes and keeps its name; the dotted ID is
	// 36 raw but 56 encoded bytes, and the non-ASCII one 41, so both are
	// shortened to names of letters, digits, - and _ only.
	want := []string{"tbk-ix-a.b-1", shortened("sensor.array.cal.notes.v2.x", 40, 1), shortened("überblick_der_kalibrierungen", 40, 1)}
	got := anchors(html)
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("%v, want %v", got, want)
	}
	for _, id := range got[1:] {
		if unsafeName.MatchString(id) || len(id) > 40 {
			t.Fatalf("shortened anchor %s", id)
		}
	}
}

// contentClose is the offset of the closing tag of <div id="content">,
// matching nested div tags; -1 when there is none.
func contentClose(html string) int {
	start := strings.Index(html, `<div id="content">`)
	if start < 0 {
		return -1
	}
	depth := 0
	for _, m := range regexp.MustCompile(`<div\b|</div>`).FindAllStringIndex(html[start:], -1) {
		if html[start+m[0]:start+m[1]] == "</div>" {
			depth--
		} else {
			depth++
		}
		if depth == 0 {
			return start + m[0]
		}
	}
	return -1
}

// The print index goes inside the content container of standalone output,
// with or without a footer, and at the end of embedded output; nothing ever
// follows </html>.
func TestPrintIndexPlacement(t *testing.T) {
	for _, c := range []struct {
		name    string
		options []string
		files   map[string]string
		attrs   []string
		footer  bool
		embed   bool
	}{
		{name: "standalone with footer", footer: true},
		{name: "standalone without footer", attrs: []string{"nofooter"}},
		{name: "standalone without footer and with a docinfo footer div", attrs: []string{"nofooter", "docinfo=shared-footer"},
			files: map[string]string{"docinfo-footer.html": "<div class=\"trailer\"><div>after content</div></div>\n"}},
		{name: "embedded", options: []string{"-s"}, embed: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			html, err := convertIndexWith(t, indexBook, c.options, c.files, c.attrs...)
			if err != nil {
				t.Fatal(err, html)
			}
			at := strings.Index(html, `<div class="sect1 tbk-print-index">`)
			if at < 0 || strings.Count(html, `<div class="sect1 tbk-print-index">`) != 1 {
				t.Fatalf("one print index expected:\n%s", html)
			}
			if end := strings.LastIndex(html, "</html>"); end >= 0 && strings.TrimSpace(html[end+len("</html>"):]) != "" {
				t.Fatalf("content after </html>: %q", html[end:])
			}
			if c.embed {
				if strings.Contains(html, "</html>") || !strings.HasSuffix(strings.TrimSpace(html), "</div></div>") {
					t.Fatalf("embedded output should end with the index:\n%s", html[max(0, len(html)-300):])
				}
				return
			}
			open, close := strings.Index(html, `<div id="content">`), contentClose(html)
			if open < 0 || close < 0 || at < open || at > close {
				t.Fatalf("index at %d is not inside #content [%d, %d]", at, open, close)
			}
			if strings.Contains(html, `<div id="footer">`) != c.footer {
				t.Fatalf("footer present %v, want %v", !c.footer, c.footer)
			}
			if body := strings.Index(html, "</body>"); body < close {
				t.Fatalf("</body> at %d before the content close at %d", body, close)
			}
		})
	}
}
