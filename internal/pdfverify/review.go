package pdfverify

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// ReviewTheme is one rendering of the reviewed entry. The first theme in a
// manifest is the reference the others are compared with.
type ReviewTheme struct {
	Name string `json:"name"`
	PDF  string `json:"pdf"`
}

// ReviewManifest configures a read-only review of one entry rendered in one
// or more reading themes. Every check except theme parity is opt-in.
type ReviewManifest struct {
	SchemaVersion int           `json:"schema_version"`
	Themes        []ReviewTheme `json:"themes"`
	// Links inspects link annotations in every theme.
	Links bool `json:"links,omitempty"`
	// RawIDPattern is an RE2 pattern for anchor-shaped IDs that must not
	// appear in extracted text, such as `\b(?:sec|fig)-[a-z0-9-]+\b`.
	RawIDPattern string `json:"raw_id_pattern,omitempty"`
	// RawIDAllow lists exact matches that are intentional.
	RawIDAllow []string `json:"raw_id_allow,omitempty"`
	// ExpectedText lists terms that must appear somewhere in the entry.
	// Matching tolerates line breaks, including after a hyphen.
	ExpectedText []string `json:"expected_text,omitempty"`
	// PrintIndex uses the pdf-verify print-index format.
	PrintIndex *PrintIndex `json:"print_index,omitempty"`
	// DestinationMode "source-anchor" compares named destinations by the
	// source anchor they encode, for renderers whose destination names embed
	// a per-render file name.
	DestinationMode string `json:"destination_mode,omitempty"`
	// TolerateLongNames accepts Poppler's over-length name token warning, as
	// in pdf-verify.
	TolerateLongNames bool `json:"tolerate_long_names,omitempty"`
}

// ReviewCheck summarizes one check. State is "checked" or "not-configured".
type ReviewCheck struct {
	State    string         `json:"state"`
	Findings int            `json:"findings"`
	Counts   map[string]int `json:"counts,omitempty"`
}

// ReviewFinding is one problem. A finding seen identically in several themes
// is reported once, listing those themes.
type ReviewFinding struct {
	Check   string   `json:"check"`
	Page    int      `json:"page,omitempty"`
	Themes  []string `json:"themes"`
	Message string   `json:"message"`
}

type ReviewedTheme struct {
	Name      string `json:"name"`
	PDFSHA256 string `json:"pdf_sha256"`
	Pages     int    `json:"pages"`
}

// ReviewReport is advisory unless the caller gates on it. Passed is true
// only when there are no findings.
type ReviewReport struct {
	SchemaVersion int                    `json:"schema_version"`
	Themes        []ReviewedTheme        `json:"themes"`
	Checks        map[string]ReviewCheck `json:"checks"`
	Findings      []ReviewFinding        `json:"findings"`
	ExternalHosts map[string]int         `json:"external_hosts,omitempty"`
	Index         []IndexResult          `json:"print_index,omitempty"`
	Passed        bool                   `json:"passed"`
	Limits        string                 `json:"limits"`
}

const reviewLimits = "Text extraction only: no judgment of visual quality, color or layout. Text split across a page break is not matched."

func ReadReviewManifest(name string) (ReviewManifest, error) {
	var m ReviewManifest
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

func (m ReviewManifest) Validate() error {
	if m.SchemaVersion != 1 || len(m.Themes) == 0 || len(m.Themes) > 16 {
		return fmt.Errorf("invalid review manifest: schema_version 1 and 1 to 16 themes required")
	}
	names := map[string]bool{}
	for _, t := range m.Themes {
		if strings.TrimSpace(t.Name) != t.Name || t.Name == "" || strings.ContainsAny(t.Name, "\r\n") || names[t.Name] || t.PDF == "" {
			return fmt.Errorf("invalid or duplicate review theme %q", t.Name)
		}
		names[t.Name] = true
	}
	if m.RawIDPattern != "" {
		if _, err := regexp.Compile(m.RawIDPattern); err != nil {
			return fmt.Errorf("invalid raw_id_pattern: %w", err)
		}
	} else if len(m.RawIDAllow) != 0 {
		return fmt.Errorf("raw_id_allow requires raw_id_pattern")
	}
	for _, x := range m.ExpectedText {
		if strings.TrimSpace(x) == "" || strings.ContainsAny(x, "\r\n") {
			return fmt.Errorf("invalid expected_text entry %q", x)
		}
	}
	if m.PrintIndex != nil {
		if err := m.PrintIndex.validate(0); err != nil {
			return err
		}
	}
	if m.DestinationMode != "" && m.DestinationMode != "source-anchor" {
		return fmt.Errorf("unsupported destination_mode %q", m.DestinationMode)
	}
	return nil
}

// anchorDestinations keys destinations by the source anchor they encode.
// Names that encode no anchor are kept as they are.
func anchorDestinations(dests map[string]int) (map[string]int, []string) {
	out := map[string]int{}
	conflicts := []string{}
	for name, page := range dests {
		key := name
		if anchor := sourceAnchor(name); anchor != "" {
			key = anchor
		}
		if prior, ok := out[key]; ok && prior != page {
			conflicts = append(conflicts, key)
		}
		out[key] = page
	}
	return out, conflicts
}

// layout is pdftotext -bbox-layout output: words grouped into lines.
type layout struct {
	Pages []struct {
		Width  float64 `xml:"width,attr"`
		Height float64 `xml:"height,attr"`
		Lines  []struct {
			Words []string `xml:"word"`
		} `xml:"flow>block>line"`
	} `xml:"body>doc>page"`
}

// pageLines extracts each page's text lines. Words are whitespace-normalized.
func pageLines(ctx context.Context, file string, pages int, policy diagnosticPolicy) ([][]string, error) {
	out := make([][]string, 0, pages)
	for first := 1; first <= pages; first += 16 {
		last := min(first+15, pages)
		data, _, err := runPolicy(ctx, policy, "pdftotext", "-f", strconv.Itoa(first), "-l", strconv.Itoa(last), "-cropbox", "-bbox-layout", "-enc", "UTF-8", file, "-")
		if err != nil {
			return nil, err
		}
		var doc layout
		if err = xml.Unmarshal(data, &doc); err != nil || len(doc.Pages) != last-first+1 {
			return nil, fmt.Errorf("invalid layout extraction for pages %d-%d: %v", first, last, err)
		}
		for _, p := range doc.Pages {
			lines := []string{}
			for _, l := range p.Lines {
				words := []string{}
				for _, w := range l.Words {
					words = append(words, strings.Fields(w)...)
				}
				if len(words) > 0 {
					lines = append(lines, strings.Join(words, " "))
				}
			}
			out = append(out, lines)
		}
	}
	return out, nil
}

// joinedText joins a page's lines for pattern search: a line ending in a
// hyphen continues the next line without a space, so a broken ID such as
// "sec-" + "alpha" is still found.
func joinedText(lines []string) string {
	var b strings.Builder
	for i, l := range lines {
		if i > 0 && !strings.HasSuffix(lines[i-1], "-") {
			b.WriteByte(' ')
		}
		b.WriteString(l)
	}
	return b.String()
}

// termPattern matches a term across line breaks: at a space, after a hyphen
// in the term, as a soft hyphenation break inside a word ("veri-" +
// "fication"), or as a bare break after "." or "/" in long identifiers.
func termPattern(term string) *regexp.Regexp {
	words := strings.Fields(term)
	var b strings.Builder
	for wi, w := range words {
		if wi > 0 {
			b.WriteString(`\s+`)
		}
		runes := []rune(w)
		for i, r := range runes {
			b.WriteString(regexp.QuoteMeta(string(r)))
			if i == len(runes)-1 {
				continue
			}
			switch r {
			case '-', '.', '/':
				b.WriteString(`\n?`)
			default:
				b.WriteString(`(?:-\n)?`)
			}
		}
	}
	return regexp.MustCompile(b.String())
}

type reviewer struct {
	report ReviewReport
	merged map[string]int
}

func (v *reviewer) add(check string, page int, theme, message string) {
	key := check + "\x00" + strconv.Itoa(page) + "\x00" + message
	if i, ok := v.merged[key]; ok {
		if f := &v.report.Findings[i]; f.Themes[len(f.Themes)-1] != theme {
			f.Themes = append(f.Themes, theme)
		}
		return
	}
	v.merged[key] = len(v.report.Findings)
	v.report.Findings = append(v.report.Findings, ReviewFinding{check, page, []string{theme}, message})
}

// Review inspects one entry rendered in each manifest theme. It reads the
// PDFs and never modifies them.
func Review(ctx context.Context, m ReviewManifest) (ReviewReport, error) {
	v := &reviewer{report: ReviewReport{SchemaVersion: 1, Themes: []ReviewedTheme{}, Checks: map[string]ReviewCheck{}, Findings: []ReviewFinding{}, Limits: reviewLimits}, merged: map[string]int{}}
	if err := m.Validate(); err != nil {
		return v.report, err
	}
	policy := diagnosticPolicy{longNames: m.TolerateLongNames, emptyPages: true}
	evidence := make([]PDFEvidence, len(m.Themes))
	files := make([]string, len(m.Themes))
	for i, t := range m.Themes {
		file, err := filepath.Abs(t.PDF)
		if err != nil {
			return v.report, err
		}
		if info, err := os.Stat(file); err != nil || !info.Mode().IsRegular() {
			return v.report, fmt.Errorf("theme %s: expected regular PDF file: %s", t.Name, t.PDF)
		}
		files[i] = file
		if evidence[i], err = snapshotWith(ctx, file, policy); err != nil {
			return v.report, fmt.Errorf("theme %s: %w", t.Name, err)
		}
		v.report.Themes = append(v.report.Themes, ReviewedTheme{t.Name, evidence[i].SHA256, len(evidence[i].Pages)})
	}
	reference := m.Themes[0].Name
	// Theme parity: physical structure and per-page text match the reference.
	compared := evidence
	if m.DestinationMode == "source-anchor" {
		compared = make([]PDFEvidence, len(evidence))
		for i, e := range evidence {
			var conflicts []string
			e.Destinations, conflicts = anchorDestinations(e.Destinations)
			for _, anchor := range conflicts {
				v.add("parity", 0, m.Themes[i].Name, "source anchor names destinations on different pages: "+anchor)
			}
			compared[i] = e
		}
	}
	for i := 1; i < len(m.Themes); i++ {
		c, err := compareEvidence("edition", compared[0], compared[i])
		if err != nil {
			return v.report, err
		}
		for _, f := range c.Findings {
			v.add("parity", f.Page, m.Themes[i].Name, f.Message+" (compared with "+reference+")")
		}
	}
	v.check("parity", true, nil)
	// Text checks read every theme, so a defect present in only one theme is
	// attributed to it and an identical one is reported once.
	var rawID *regexp.Regexp
	if m.RawIDPattern != "" {
		rawID = regexp.MustCompile(m.RawIDPattern)
	}
	allowed := map[string]bool{}
	for _, a := range m.RawIDAllow {
		allowed[a] = true
	}
	terms := make([]*regexp.Regexp, len(m.ExpectedText))
	for i, x := range m.ExpectedText {
		terms[i] = termPattern(x)
	}
	rawCount := 0
	for i, t := range m.Themes {
		lines, err := pageLines(ctx, files[i], len(evidence[i].Pages), policy)
		if err != nil {
			return v.report, fmt.Errorf("theme %s: %w", t.Name, err)
		}
		found := make([]bool, len(terms))
		for page, l := range lines {
			if rawID != nil {
				seen := map[string]bool{}
				for _, id := range rawID.FindAllString(joinedText(l), -1) {
					if !allowed[id] && !seen[id] {
						seen[id] = true
						if i == 0 {
							rawCount++
						}
						v.add("raw-ids", page+1, t.Name, "anchor-shaped ID in extracted text: "+id)
					}
				}
			}
			text := strings.Join(l, "\n")
			for n, p := range terms {
				found[n] = found[n] || p.MatchString(text)
			}
		}
		for n, ok := range found {
			if !ok {
				v.add("expected-text", 0, t.Name, "expected text not found: "+m.ExpectedText[n])
			}
		}
	}
	v.check("raw-ids", rawID != nil, map[string]int{"distinct_per_page": rawCount})
	v.check("expected-text", len(terms) > 0, map[string]int{"terms": len(terms)})
	// Links: internal links must resolve to a named destination or page.
	if m.Links {
		v.report.ExternalHosts = map[string]int{}
		counts := map[string]int{}
		for i, t := range m.Themes {
			data, err := run(ctx, "qpdf", "--json=2", "--json-key=pages", "--json-key=qpdf", "--json-stream-data=none", files[i])
			if err != nil {
				return v.report, fmt.Errorf("theme %s: %w", t.Name, err)
			}
			err = walkLinks(data, len(evidence[i].Pages), evidence[i].Destinations, func(l linkVisit) {
				switch {
				case l.invalid != "":
					v.add("links", l.page, t.Name, "unresolved link: "+l.invalid)
					if i == 0 {
						counts["unresolved"]++
					}
				case l.external && i == 0:
					counts["external"]++
					host := "(unknown)"
					if u, err := url.Parse(l.uri); err == nil && u.Host != "" {
						host = u.Host
					}
					v.report.ExternalHosts[host]++
				case l.internal && i == 0:
					counts["internal"]++
				}
			})
			if err != nil {
				return v.report, fmt.Errorf("theme %s: %w", t.Name, err)
			}
		}
		v.check("links", true, counts)
	} else {
		v.check("links", false, nil)
	}
	// Print index: index page labels resolve to the expected destinations.
	if m.PrintIndex != nil {
		for i, t := range m.Themes {
			r := Report{Pages: len(evidence[i].Pages), Destinations: evidence[i].Destinations, Expectations: Manifest{TolerateLongNames: m.TolerateLongNames}}
			geometry := make([][2]float64, 0, r.Pages)
			for _, p := range evidence[i].Pages {
				geometry = append(geometry, [2]float64{p.Width, p.Height})
			}
			if err := r.inspectIndex(ctx, files[i], *m.PrintIndex, geometry); err != nil {
				return v.report, fmt.Errorf("theme %s: %w", t.Name, err)
			}
			for _, f := range r.Findings {
				v.add("print-index", f.Page, t.Name, f.Message)
			}
			if i == 0 {
				v.report.Index = r.Index
			}
		}
		v.check("print-index", true, map[string]int{"entries": len(m.PrintIndex.Entries)})
	} else {
		v.check("print-index", false, nil)
	}
	for i, file := range files {
		after, err := fingerprint(file)
		if err != nil || after != evidence[i].SHA256 {
			return v.report, fmt.Errorf("theme %s: PDF changed during review", m.Themes[i].Name)
		}
	}
	v.report.Passed = len(v.report.Findings) == 0
	return v.report, nil
}

// check records a check's state and its number of distinct findings.
func (v *reviewer) check(name string, configured bool, counts map[string]int) {
	if !configured {
		v.report.Checks[name] = ReviewCheck{State: "not-configured"}
		return
	}
	n := 0
	for _, f := range v.report.Findings {
		if f.Check == name {
			n++
		}
	}
	v.report.Checks[name] = ReviewCheck{State: "checked", Findings: n, Counts: counts}
}
