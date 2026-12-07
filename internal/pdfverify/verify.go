// Package pdfverify preflights trusted PDF artifacts using Poppler.
package pdfverify

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

type TextExpectation struct {
	Page int    `json:"page"`
	Text string `json:"text"`
}

// TextBoundsExemption permits extracted words on one physical page whose
// text equals Text to extend past the configured bounds, for example a
// decorative display numeral that intentionally bleeds off the page.
type TextBoundsExemption struct {
	Page int    `json:"page"`
	Text string `json:"text"`
}
type Manifest struct {
	SchemaVersion    int               `json:"schema_version"`
	Pages            int               `json:"pages"`
	EmbeddedFonts    bool              `json:"embedded_fonts"`
	UnicodeMaps      bool              `json:"unicode_maps"`
	MinWords         int               `json:"min_words_per_page"`
	Margin           float64           `json:"text_margin_pt"`
	Destinations     map[string]int    `json:"destinations"`
	Text             []TextExpectation `json:"text"`
	InternalLinks    bool              `json:"internal_links"`
	MinInternalLinks int               `json:"min_internal_links"`
	PrintIndex       *PrintIndex       `json:"print_index,omitempty"`
	// TolerateLongNames accepts Poppler's warning about name tokens longer
	// than the 127-byte PDF limit, which some renderers emit for long
	// destination names. Every other diagnostic still fails verification.
	TolerateLongNames bool `json:"tolerate_long_names,omitempty"`
	// TextBoundsExemptions lists explicit intentional bleed exceptions.
	TextBoundsExemptions []TextBoundsExemption `json:"text_bounds_exemptions,omitempty"`
	// ReplacementCharacterExemptions lists extracted words on a page that
	// intentionally show U+FFFD, such as text about decoder error handling.
	ReplacementCharacterExemptions []TextBoundsExemption `json:"replacement_character_exemptions,omitempty"`
}
type Finding struct {
	Rule    string `json:"rule"`
	Page    int    `json:"page,omitempty"`
	Message string `json:"message"`
}
type Report struct {
	SchemaVersion int            `json:"schema_version"`
	PDFSHA256     string         `json:"pdf_sha256"`
	Expectations  Manifest       `json:"expectations"`
	Pages         int            `json:"pages"`
	Fonts         int            `json:"fonts"`
	Destinations  map[string]int `json:"destinations"`
	WordsPerPage  []int          `json:"words_per_page"`
	Findings      []Finding      `json:"findings"`
	Passed        bool           `json:"passed"`
	Links         *Links         `json:"links,omitempty"`
	Index         []IndexResult  `json:"print_index,omitempty"`
	// LongNameDiagnostics counts tolerated over-length name token warnings.
	LongNameDiagnostics int `json:"long_name_diagnostics,omitempty"`
	// TextBoundsExempted counts out-of-bounds word boxes excused by an exemption.
	TextBoundsExempted int `json:"text_bounds_exempted,omitempty"`
	// EmptyPageDiagnostics counts Poppler "no word list" lines from word-box
	// extraction, each explained by a page with no extracted words.
	EmptyPageDiagnostics int `json:"empty_page_diagnostics,omitempty"`
	// ReplacementCharactersExempted counts U+FFFD characters in exempted words.
	ReplacementCharactersExempted int `json:"replacement_characters_exempted,omitempty"`
}

func ReadManifest(name string) (Manifest, error) {
	var m Manifest
	b, err := os.ReadFile(name)
	if err != nil {
		return m, err
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err = d.Decode(&m); err != nil {
		return m, err
	}
	if err = d.Decode(new(any)); err != io.EOF {
		return m, fmt.Errorf("trailing manifest JSON")
	}
	return m, m.Validate()
}
func (m Manifest) Validate() error {
	if m.SchemaVersion != 1 || m.Pages < 0 || m.MinWords < 0 || m.Margin < 0 || math.IsNaN(m.Margin) || math.IsInf(m.Margin, 0) {
		return fmt.Errorf("invalid PDF verification manifest")
	}
	if m.MinInternalLinks < 0 || (m.MinInternalLinks > 0 && !m.InternalLinks) {
		return fmt.Errorf("invalid internal link expectations")
	}
	if m.PrintIndex != nil {
		if err := m.PrintIndex.validate(m.Pages); err != nil {
			return err
		}
	}
	for name, page := range m.Destinations {
		if strings.TrimSpace(name) == "" || page < 1 || strings.ContainsAny(name, "\r\n\"") || (m.Pages > 0 && page > m.Pages) {
			return fmt.Errorf("invalid destination expectation %q", name)
		}
	}
	for _, x := range m.Text {
		if x.Page < 1 || strings.TrimSpace(x.Text) == "" || (m.Pages > 0 && x.Page > m.Pages) {
			return fmt.Errorf("invalid text expectation")
		}
	}
	seen := map[TextBoundsExemption]bool{}
	for _, x := range m.TextBoundsExemptions {
		if x.Page < 1 || x.Text == "" || len(strings.Fields(x.Text)) != 1 || strings.TrimSpace(x.Text) != x.Text || (m.Pages > 0 && x.Page > m.Pages) || seen[x] {
			return fmt.Errorf("invalid text-bounds exemption")
		}
		seen[x] = true
	}
	clear(seen)
	for _, x := range m.ReplacementCharacterExemptions {
		if x.Page < 1 || len(strings.Fields(x.Text)) != 1 || strings.TrimSpace(x.Text) != x.Text || !strings.Contains(x.Text, "\uFFFD") || (m.Pages > 0 && x.Page > m.Pages) || seen[x] {
			return fmt.Errorf("invalid replacement-character exemption")
		}
		seen[x] = true
	}
	return nil
}

type bounded struct {
	bytes.Buffer
	overflow bool
}

func (b *bounded) Write(p []byte) (int, error) {
	n := len(p)
	left := (32 << 20) - b.Len()
	if len(p) > left {
		b.overflow = true
		p = p[:left]
	}
	_, _ = b.Buffer.Write(p)
	return n, nil
}
func run(ctx context.Context, name string, args ...string) ([]byte, error) {
	out, _, err := runPolicy(ctx, diagnosticPolicy{}, name, args...)
	return out, err
}

// longNameDiagnostic is the exact Poppler lexer warning for a name token over
// the PDF specification's 127-byte limit, with or without a byte offset.
var longNameDiagnostic = regexp.MustCompile(`^Syntax (?:Error|Warning)(?: \([0-9]+\))?: Warning: name token is longer than what the specification says it can be$`)

// emptyPageDiagnostic is the exact line pdftotext -bbox writes for each page
// that yields no words, such as an intentionally blank verso.
const emptyPageDiagnostic = "no word list"

// diagnosticPolicy names the exact diagnostic lines a run may tolerate. Every
// other diagnostic fails the run.
type diagnosticPolicy struct{ longNames, emptyPages bool }
type diagnosticCounts struct{ longNames, emptyPages int }

// classifyDiagnostics counts tolerated lines. It reports false if any
// nonblank line is not tolerated by the policy or if no line was counted.
func classifyDiagnostics(stderr string, p diagnosticPolicy) (diagnosticCounts, bool) {
	var c diagnosticCounts
	for _, line := range strings.Split(stderr, "\n") {
		line = strings.TrimRight(line, "\r")
		switch {
		case line == "":
		case p.longNames && longNameDiagnostic.MatchString(line):
			c.longNames++
		case p.emptyPages && line == emptyPageDiagnostic:
			c.emptyPages++
		default:
			return diagnosticCounts{}, false
		}
	}
	return c, c.longNames+c.emptyPages > 0
}

// runPolicy runs a tool and fails on any diagnostic the policy does not name.
func runPolicy(ctx context.Context, p diagnosticPolicy, name string, args ...string) ([]byte, diagnosticCounts, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	var out, errs bounded
	cmd.Stdout, cmd.Stderr = &out, &errs
	err := cmd.Run()
	var counts diagnosticCounts
	tolerated := errs.Len() == 0
	if err == nil && !out.overflow && !errs.overflow && errs.Len() != 0 {
		counts, tolerated = classifyDiagnostics(errs.String(), p)
	}
	if err != nil || out.overflow || errs.overflow || !tolerated {
		return nil, diagnosticCounts{}, fmt.Errorf("%s failed or reported diagnostics: %v; %s", name, err, strings.TrimSpace(errs.String()))
	}
	return out.Bytes(), counts, nil
}

// countLongNameDiagnostics returns the number of lines when every nonblank
// line is an over-length name warning, and zero otherwise.
func countLongNameDiagnostics(stderr string) int {
	c, ok := classifyDiagnostics(stderr, diagnosticPolicy{longNames: true})
	if !ok {
		return 0
	}
	return c.longNames
}

// zeroWordPages counts extracted pages without words.
func zeroWordPages(pages []page) int {
	n := 0
	for _, p := range pages {
		if len(p.Words) == 0 {
			n++
		}
	}
	return n
}

// poppler runs a Poppler tool under the report's diagnostic policy.
func (r *Report) poppler(ctx context.Context, name string, args ...string) ([]byte, error) {
	out, counts, err := runPolicy(ctx, diagnosticPolicy{longNames: r.Expectations.TolerateLongNames}, name, args...)
	r.LongNameDiagnostics += counts.longNames
	return out, err
}

var pagesPattern = regexp.MustCompile(`(?m)^Pages:\s+([0-9]+)\s*$`)
var destinationPattern = regexp.MustCompile(`^\s*([0-9]+)\s+\[[^\]]*\]\s+"([^"]*)"\s*$`)

func destinations(data []byte, pages int) (map[string]int, error) {
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) == 0 || !strings.HasPrefix(strings.TrimSpace(lines[0]), "Page") || !strings.Contains(lines[0], "Destination") {
		return nil, fmt.Errorf("unrecognized pdfinfo -dests output")
	}
	out := map[string]int{}
	for _, line := range lines[1:] {
		if strings.TrimSpace(line) == "" {
			continue
		}
		m := destinationPattern.FindStringSubmatch(line)
		if m == nil {
			return nil, fmt.Errorf("unrecognized named destination row")
		}
		p, err := strconv.Atoi(m[1])
		if err != nil || p < 1 || p > pages || out[m[2]] != 0 {
			return nil, fmt.Errorf("invalid or duplicate named destination")
		}
		out[m[2]] = p
	}
	return out, nil
}

type word struct {
	XMin *float64 `xml:"xMin,attr"`
	YMin *float64 `xml:"yMin,attr"`
	XMax *float64 `xml:"xMax,attr"`
	YMax *float64 `xml:"yMax,attr"`
	Text string   `xml:",chardata"`
}
type page struct {
	Width  float64 `xml:"width,attr"`
	Height float64 `xml:"height,attr"`
	Words  []word  `xml:"word"`
}
type bbox struct {
	Pages []page `xml:"body>doc>page"`
}

func finite(n float64) bool { return !math.IsNaN(n) && !math.IsInf(n, 0) }
func (r *Report) add(rule string, page int, message string) {
	r.Findings = append(r.Findings, Finding{rule, page, message})
}
func (r *Report) inspectPage(p page, number int, m Manifest) error {
	if !finite(p.Width) || !finite(p.Height) || p.Width <= 0 || p.Height <= 0 || m.Margin*2 >= math.Min(p.Width, p.Height) {
		return fmt.Errorf("invalid page geometry or margin on page %d", number)
	}
	r.WordsPerPage = append(r.WordsPerPage, len(p.Words))
	if len(p.Words) < m.MinWords {
		r.add("text-count", number, fmt.Sprintf("%d extracted words, expected at least %d", len(p.Words), m.MinWords))
	}
	text := make([]string, 0, len(p.Words))
	exempt := map[string]bool{}
	for _, x := range m.TextBoundsExemptions {
		if x.Page == number {
			exempt[x.Text] = true
		}
	}
	intended := map[string]bool{}
	for _, x := range m.ReplacementCharacterExemptions {
		if x.Page == number {
			intended[x.Text] = true
		}
	}
	outside, replacement := 0, 0
	for _, w := range p.Words {
		if w.XMin == nil || w.YMin == nil || w.XMax == nil || w.YMax == nil {
			return fmt.Errorf("missing word geometry on page %d", number)
		}
		x0, y0, x1, y1 := *w.XMin, *w.YMin, *w.XMax, *w.YMax
		if !finite(x0) || !finite(y0) || !finite(x1) || !finite(y1) || x0 > x1 || y0 > y1 {
			return fmt.Errorf("invalid word geometry on page %d", number)
		}
		const tolerance = 0.5
		if x0 < m.Margin-tolerance || y0 < m.Margin-tolerance || x1 > p.Width-m.Margin+tolerance || y1 > p.Height-m.Margin+tolerance {
			if exempt[w.Text] {
				r.TextBoundsExempted++
			} else {
				outside++
			}
		}
		if n := strings.Count(w.Text, "\uFFFD"); intended[w.Text] {
			r.ReplacementCharactersExempted += n
		} else {
			replacement += n
		}
		text = append(text, w.Text)
	}
	if outside != 0 {
		r.add("text-bounds", number, fmt.Sprintf("%d extracted word boxes exceed configured page bounds", outside))
	}
	if replacement != 0 {
		r.add("replacement-character", number, fmt.Sprintf("%d Unicode replacement characters in extracted text", replacement))
	}
	normalized := " " + strings.Join(strings.Fields(strings.Join(text, " ")), " ") + " "
	for _, x := range m.Text {
		if x.Page == number && !strings.Contains(normalized, " "+strings.Join(strings.Fields(x.Text), " ")+" ") {
			r.add("expected-text", number, "expected extracted text not found")
		}
	}
	return nil
}
func (r *Report) inspectFonts(data []byte, m Manifest) error {
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) < 2 || !strings.Contains(lines[0], "emb sub uni") || !strings.HasPrefix(lines[1], "---") {
		return fmt.Errorf("unrecognized pdffonts output")
	}
	for _, line := range lines[2:] {
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		if len(f) < 8 {
			return fmt.Errorf("unrecognized font row")
		}
		flags := f[len(f)-5 : len(f)-2]
		for _, flag := range flags {
			if flag != "yes" && flag != "no" {
				return fmt.Errorf("unrecognized font flags")
			}
		}
		r.Fonts++
		if m.EmbeddedFonts && flags[0] != "yes" {
			r.add("font-embedding", 0, "font not embedded: "+f[0])
		}
		if m.UnicodeMaps && flags[2] != "yes" {
			r.add("font-unicode-map", 0, "font has no explicit ToUnicode map: "+f[0])
		}
	}
	return nil
}

func fingerprint(file string) (string, error) {
	f, err := os.Open(file)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func Verify(ctx context.Context, file string, m Manifest) (Report, error) {
	r := Report{SchemaVersion: 1, Expectations: m, Destinations: map[string]int{}, WordsPerPage: []int{}, Findings: []Finding{}}
	if err := m.Validate(); err != nil {
		return r, err
	}
	file, err := filepath.Abs(file)
	if err != nil {
		return r, err
	}
	info, err := os.Stat(file)
	if err != nil || !info.Mode().IsRegular() {
		return r, fmt.Errorf("expected regular PDF file: %s", file)
	}
	r.PDFSHA256, err = fingerprint(file)
	if err != nil {
		return r, err
	}
	data, err := r.poppler(ctx, "pdfinfo", file)
	if err != nil {
		return r, err
	}
	match := pagesPattern.FindSubmatch(data)
	if match == nil {
		return r, fmt.Errorf("missing PDF page count")
	}
	r.Pages, err = strconv.Atoi(string(match[1]))
	if err != nil || r.Pages < 1 || r.Pages > 100000 {
		return r, fmt.Errorf("unsupported PDF page count")
	}
	if m.Pages != 0 && m.Pages != r.Pages {
		r.add("page-count", 0, fmt.Sprintf("expected %d pages, got %d", m.Pages, r.Pages))
	}
	data, err = r.poppler(ctx, "pdfinfo", "-dests", file)
	if err != nil {
		return r, err
	}
	r.Destinations, err = destinations(data, r.Pages)
	if err != nil {
		return r, err
	}
	keys := make([]string, 0, len(m.Destinations))
	for name := range m.Destinations {
		keys = append(keys, name)
	}
	sort.Strings(keys)
	for _, name := range keys {
		want, got := m.Destinations[name], r.Destinations[name]
		if got != want {
			r.add("named-destination", want, fmt.Sprintf("%s: expected page %d, got %d (0 means absent)", name, want, got))
		}
	}
	data, err = r.poppler(ctx, "pdffonts", file)
	if err != nil {
		return r, err
	}
	if err = r.inspectFonts(data, m); err != nil {
		return r, err
	}
	geometry := make([][2]float64, 0, r.Pages)
	// Chunk extraction to bound memory on long manuscripts.
	for first := 1; first <= r.Pages; first += 16 {
		last := min(first+15, r.Pages)
		var counts diagnosticCounts
		data, counts, err = runPolicy(ctx, diagnosticPolicy{longNames: m.TolerateLongNames, emptyPages: true}, "pdftotext", "-f", strconv.Itoa(first), "-l", strconv.Itoa(last), "-cropbox", "-bbox", "-enc", "UTF-8", file, "-")
		if err != nil {
			return r, err
		}
		var doc bbox
		if err = xml.Unmarshal(data, &doc); err != nil || len(doc.Pages) != last-first+1 {
			return r, fmt.Errorf("invalid bounding-box output for pages %d-%d: %v", first, last, err)
		}
		if counts.emptyPages > zeroWordPages(doc.Pages) {
			return r, fmt.Errorf("pdftotext reported %d empty pages but extracted words on pages %d-%d", counts.emptyPages, first, last)
		}
		r.LongNameDiagnostics += counts.longNames
		r.EmptyPageDiagnostics += counts.emptyPages
		for i, p := range doc.Pages {
			if err = r.inspectPage(p, first+i, m); err != nil {
				return r, err
			}
			geometry = append(geometry, [2]float64{p.Width, p.Height})
		}
	}
	for _, x := range m.Text {
		if x.Page > r.Pages {
			r.add("expected-text", x.Page, "expected page is absent")
		}
	}
	if m.InternalLinks {
		data, err = run(ctx, "qpdf", "--json=2", "--json-key=pages", "--json-key=qpdf", "--json-stream-data=none", file)
		if err != nil {
			return r, err
		}
		if err = r.inspectLinks(data, m.MinInternalLinks); err != nil {
			return r, err
		}
	}
	if m.PrintIndex != nil {
		if err = r.inspectIndex(ctx, file, *m.PrintIndex, geometry); err != nil {
			return r, err
		}
	}
	after, err := fingerprint(file)
	if err != nil || after != r.PDFSHA256 {
		return r, fmt.Errorf("PDF changed during verification")
	}
	r.Passed = len(r.Findings) == 0
	return r, nil
}

// ReadReport checks the internal accounting of a supplied preflight artifact.
// It cannot establish freshness or independently repeat the PDF inspection.
func ReadReport(name string) (Report, error) {
	b, err := os.ReadFile(name)
	if err != nil {
		return Report{}, err
	}
	return DecodeReport(b)
}

// DecodeReport validates report bytes without reading a path.
func DecodeReport(b []byte) (Report, error) {
	var r Report
	d := json.NewDecoder(bytes.NewReader(b))
	var err error
	d.DisallowUnknownFields()
	if err = d.Decode(&r); err != nil {
		return r, err
	}
	if err = d.Decode(new(any)); err != io.EOF {
		return r, fmt.Errorf("trailing PDF report JSON")
	}
	hash, err := hex.DecodeString(r.PDFSHA256)
	if r.LongNameDiagnostics < 0 || (r.LongNameDiagnostics > 0 && !r.Expectations.TolerateLongNames) {
		return r, fmt.Errorf("inconsistent long-name diagnostic count")
	}
	if r.TextBoundsExempted < 0 || (r.TextBoundsExempted > 0 && len(r.Expectations.TextBoundsExemptions) == 0) {
		return r, fmt.Errorf("inconsistent text-bounds exemption count")
	}
	if r.ReplacementCharactersExempted < 0 || (r.ReplacementCharactersExempted > 0 && len(r.Expectations.ReplacementCharacterExemptions) == 0) {
		return r, fmt.Errorf("inconsistent replacement-character exemption count")
	}
	empty := 0
	for _, n := range r.WordsPerPage {
		if n == 0 {
			empty++
		}
	}
	if r.EmptyPageDiagnostics < 0 || r.EmptyPageDiagnostics > empty {
		return r, fmt.Errorf("inconsistent empty-page diagnostic count")
	}
	if err != nil || len(hash) != 32 || r.SchemaVersion != 1 || r.Pages <= 0 || r.Fonts < 0 ||
		r.Destinations == nil || len(r.WordsPerPage) != r.Pages || r.Findings == nil || r.Passed != (len(r.Findings) == 0) {
		return r, fmt.Errorf("invalid PDF verification report")
	}
	if err = r.Expectations.Validate(); err != nil {
		return r, err
	}
	for _, n := range r.WordsPerPage {
		if n < 0 {
			return r, fmt.Errorf("invalid PDF word count")
		}
	}
	for _, n := range r.Destinations {
		if n < 1 || n > r.Pages {
			return r, fmt.Errorf("invalid PDF named destination page")
		}
	}
	for _, f := range r.Findings {
		if f.Rule == "" || f.Message == "" || f.Page < 0 {
			return r, fmt.Errorf("invalid PDF finding")
		}
	}
	if r.Expectations.InternalLinks != (r.Links != nil) || (r.Links != nil && (r.Links.Internal < 0 || r.Links.External < 0 || r.Links.Invalid < 0 || (r.Passed && (r.Links.Invalid != 0 || r.Links.Internal < r.Expectations.MinInternalLinks)))) {
		return r, fmt.Errorf("inconsistent internal link report")
	}
	if r.Expectations.PrintIndex != nil {
		if len(r.Index) != len(r.Expectations.PrintIndex.Entries) {
			return r, fmt.Errorf("inconsistent print-index result count")
		}
		lookup := destinationLookup(*r.Expectations.PrintIndex, r.Destinations)
		for i, row := range r.Index {
			e := r.Expectations.PrintIndex.Entries[i]
			if row.Page != e.Page || row.Term != e.Term || row.Column != e.Column || (r.Passed && !row.Passed) {
				return r, fmt.Errorf("inconsistent print-index result")
			}
			if row.Passed {
				want, resolved, err := resolveLabels(*r.Expectations.PrintIndex, e, r.Destinations, lookup)
				if err != nil || !slices.Equal(want, row.Expected) || !slices.Equal(resolved, row.ResolvedDestinations) || !slices.Equal(row.Expected, row.Actual) || (r.Expectations.PrintIndex.RequireAscending && !slices.IsSorted(row.Actual)) || row.Page > r.Pages {
					return r, fmt.Errorf("inconsistent print-index labels")
				}
			}
		}
	} else if len(r.Index) != 0 {
		return r, fmt.Errorf("unexpected print-index results")
	}
	if r.Passed {
		if r.Expectations.Pages > 0 && r.Expectations.Pages != r.Pages {
			return r, fmt.Errorf("inconsistent PDF page count")
		}
		for _, n := range r.WordsPerPage {
			if n < r.Expectations.MinWords {
				return r, fmt.Errorf("inconsistent PDF word count")
			}
		}
		for name, want := range r.Expectations.Destinations {
			if r.Destinations[name] != want {
				return r, fmt.Errorf("inconsistent PDF named destination")
			}
		}
		for _, x := range r.Expectations.Text {
			if x.Page > r.Pages {
				return r, fmt.Errorf("inconsistent PDF text expectation")
			}
		}
	}
	return r, nil
}
