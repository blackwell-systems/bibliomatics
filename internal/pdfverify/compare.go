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
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
)

type PageEvidence struct {
	Width      float64 `json:"width_pt"`
	Height     float64 `json:"height_pt"`
	Words      int     `json:"words"`
	TextSHA256 string  `json:"text_sha256"`
}

type PDFEvidence struct {
	SHA256       string         `json:"sha256"`
	Pages        []PageEvidence `json:"pages"`
	Destinations map[string]int `json:"destinations"`
	// Reading holds the outline and catalog evidence of edition mode.
	Reading *ReadingEvidence `json:"reading,omitempty"`
}

type Comparison struct {
	SchemaVersion int         `json:"schema_version"`
	Mode          string      `json:"mode"`
	Reference     PDFEvidence `json:"reference"`
	Candidate     PDFEvidence `json:"candidate"`
	ByteEqual     bool        `json:"byte_equal"`
	Findings      []Finding   `json:"findings"`
	Passed        bool        `json:"passed"`
}

func validDigest(s string) bool {
	b, err := hex.DecodeString(s)
	return err == nil && len(b) == sha256.Size && s == strings.ToLower(s)
}

func (e PDFEvidence) validate() error {
	if !validDigest(e.SHA256) || len(e.Pages) == 0 || len(e.Pages) > 100000 || e.Destinations == nil {
		return fmt.Errorf("invalid PDF comparison evidence")
	}
	for _, p := range e.Pages {
		if !finite(p.Width) || !finite(p.Height) || p.Width <= 0 || p.Height <= 0 || p.Words < 0 || !validDigest(p.TextSHA256) {
			return fmt.Errorf("invalid PDF page comparison evidence")
		}
	}
	for _, page := range e.Destinations {
		if page < 1 || page > len(e.Pages) {
			return fmt.Errorf("invalid PDF comparison destination")
		}
	}
	return nil
}

func snapshot(ctx context.Context, file string) (PDFEvidence, error) {
	return snapshotWith(ctx, file, diagnosticPolicy{emptyPages: true})
}

// editionSnapshot is snapshot plus the outline and catalog evidence.
func editionSnapshot(ctx context.Context, file string) (PDFEvidence, error) {
	e, err := snapshot(ctx, file)
	if err != nil {
		return e, err
	}
	if e.Reading, err = readingEvidence(ctx, file); err != nil {
		return e, err
	}
	return e, nil
}

func snapshotFor(ctx context.Context, file, mode string) (PDFEvidence, error) {
	if mode == "edition" {
		return editionSnapshot(ctx, file)
	}
	return snapshot(ctx, file)
}

func snapshotWith(ctx context.Context, file string, policy diagnosticPolicy) (PDFEvidence, error) {
	e := PDFEvidence{Pages: []PageEvidence{}}
	var err error
	e.SHA256, err = fingerprint(file)
	if err != nil {
		return e, err
	}
	data, _, err := runPolicy(ctx, diagnosticPolicy{longNames: policy.longNames}, "pdfinfo", file)
	if err != nil {
		return e, err
	}
	match := pagesPattern.FindSubmatch(data)
	if match == nil {
		return e, fmt.Errorf("missing PDF page count")
	}
	count, err := strconv.Atoi(string(match[1]))
	if err != nil || count < 1 || count > 100000 {
		return e, fmt.Errorf("unsupported PDF page count")
	}
	data, _, err = runPolicy(ctx, diagnosticPolicy{longNames: policy.longNames}, "pdfinfo", "-dests", file)
	if err != nil {
		return e, err
	}
	e.Destinations, err = destinations(data, count)
	if err != nil {
		return e, err
	}
	for first := 1; first <= count; first += 16 {
		last := min(first+15, count)
		var counts diagnosticCounts
		data, counts, err = runPolicy(ctx, policy, "pdftotext", "-f", strconv.Itoa(first), "-l", strconv.Itoa(last), "-cropbox", "-bbox", "-enc", "UTF-8", file, "-")
		if err != nil {
			return e, err
		}
		var doc bbox
		if err = xml.Unmarshal(data, &doc); err != nil || len(doc.Pages) != last-first+1 {
			return e, fmt.Errorf("invalid PDF comparison extraction for pages %d-%d: %v", first, last, err)
		}
		if counts.emptyPages > zeroWordPages(doc.Pages) {
			return e, fmt.Errorf("pdftotext reported %d empty pages but extracted words on pages %d-%d", counts.emptyPages, first, last)
		}
		for _, p := range doc.Pages {
			words := make([]string, 0, len(p.Words))
			for _, w := range p.Words {
				words = append(words, strings.Fields(w.Text)...)
			}
			text := strings.Join(words, " ")
			hash := sha256.Sum256([]byte(text))
			e.Pages = append(e.Pages, PageEvidence{p.Width, p.Height, len(words), hex.EncodeToString(hash[:])})
		}
	}
	if err = e.validate(); err != nil {
		return e, err
	}
	return e, nil
}

// compareEvidence is shared by the command and report validation. Edition mode
// intentionally compares physical page structure, not visual appearance.
func compareEvidence(mode string, a, b PDFEvidence) (Comparison, error) {
	r := Comparison{SchemaVersion: 1, Mode: mode, Reference: a, Candidate: b, ByteEqual: a.SHA256 == b.SHA256, Findings: []Finding{}}
	if mode != "edition" && mode != "bytes" {
		return r, fmt.Errorf("comparison mode must be edition or bytes")
	}
	for _, e := range []PDFEvidence{a, b} {
		if err := e.validate(); err != nil {
			return r, err
		}
	}
	if r.ByteEqual && !reflect.DeepEqual(a, b) {
		return r, fmt.Errorf("identical PDF digests have inconsistent extraction evidence")
	}
	add := func(rule string, page int, message string) {
		r.Findings = append(r.Findings, Finding{rule, page, message})
	}
	if mode == "bytes" && !r.ByteEqual {
		add("byte-identity", 0, "PDF SHA-256 digests differ")
	}
	if mode == "edition" {
		switch {
		case a.Reading != nil && b.Reading != nil:
			compareReading(a.Reading, b.Reading, add)
		case (a.Reading == nil) != (b.Reading == nil):
			return r, fmt.Errorf("only one PDF has outline and catalog evidence")
		}
		if len(a.Pages) != len(b.Pages) {
			add("page-count", 0, "physical page counts differ")
		}
		if !maps.Equal(a.Destinations, b.Destinations) {
			add("named-destinations", 0, "named destination sets or physical pages differ")
		}
		hasText := [2]bool{}
		for i, e := range []PDFEvidence{a, b} {
			for _, p := range e.Pages {
				hasText[i] = hasText[i] || p.Words > 0
			}
		}
		if !hasText[0] || !hasText[1] {
			add("text-unavailable", 0, "edition comparison requires extractable text in both PDFs")
		}
		for i := 0; i < min(len(a.Pages), len(b.Pages)); i++ {
			x, y := a.Pages[i], b.Pages[i]
			if x.Width != y.Width || x.Height != y.Height {
				add("page-dimensions", i+1, "physical crop-box dimensions differ")
			}
			if x.Words != y.Words || x.TextSHA256 != y.TextSHA256 {
				add("page-text", i+1, "normalized extracted text differs")
			}
		}
	}
	r.Passed = len(r.Findings) == 0
	return r, nil
}

// Compare inspects two distinct, trusted PDF files. It never renders or
// asserts that the caller independently built them.
func Compare(ctx context.Context, reference, candidate, mode string) (Comparison, error) {
	var zero Comparison
	if mode != "edition" && mode != "bytes" {
		return zero, fmt.Errorf("comparison mode must be edition or bytes")
	}
	paths := []string{reference, candidate}
	infos := make([]os.FileInfo, len(paths))
	for i, p := range paths {
		var err error
		paths[i], err = filepath.Abs(p)
		if err != nil {
			return zero, err
		}
		infos[i], err = os.Stat(paths[i])
		if err != nil || !infos[i].Mode().IsRegular() {
			return zero, fmt.Errorf("expected regular PDF file: %s", p)
		}
	}
	if os.SameFile(infos[0], infos[1]) {
		return zero, fmt.Errorf("comparison requires two distinct PDF files")
	}
	a, err := snapshotFor(ctx, paths[0], mode)
	if err != nil {
		return zero, err
	}
	b, err := snapshotFor(ctx, paths[1], mode)
	if err != nil {
		return zero, err
	}
	for i, want := range []string{a.SHA256, b.SHA256} {
		got, err := fingerprint(paths[i])
		if err != nil || got != want {
			return zero, fmt.Errorf("PDF changed during comparison")
		}
	}
	return compareEvidence(mode, a, b)
}

func ReadComparison(name string) (Comparison, error) {
	b, err := os.ReadFile(name)
	if err != nil {
		return Comparison{}, err
	}
	return DecodeComparison(b)
}

// DecodeComparison validates report bytes without reading a path.
func DecodeComparison(b []byte) (Comparison, error) {
	var r Comparison
	d := json.NewDecoder(bytes.NewReader(b))
	var err error
	d.DisallowUnknownFields()
	if err = d.Decode(&r); err != nil {
		return r, err
	}
	if err = d.Decode(new(any)); err != io.EOF {
		return r, fmt.Errorf("trailing comparison JSON")
	}
	want, err := compareEvidence(r.Mode, r.Reference, r.Candidate)
	if err != nil {
		return r, err
	}
	if !reflect.DeepEqual(want, r) {
		return r, fmt.Errorf("inconsistent PDF comparison report")
	}
	return r, nil
}

// Snapshot reads the evidence an edition comparison uses from one trusted
// PDF file (pages, text, destinations, outline and catalog), so a caller
// comparing one reference with several candidates can read the reference
// once (see CompareWithSnapshot).
func Snapshot(ctx context.Context, file string) (PDFEvidence, error) {
	abs, err := filepath.Abs(file)
	if err != nil {
		return PDFEvidence{}, err
	}
	return editionSnapshot(ctx, abs)
}

// CompareWithSnapshot is Compare with the reference's evidence already
// read by Snapshot. It requires the reference file to be unchanged (same
// digest) and distinct from the candidate.
func CompareWithSnapshot(ctx context.Context, reference string, ref PDFEvidence, candidate, mode string) (Comparison, error) {
	var zero Comparison
	if mode != "edition" && mode != "bytes" {
		return zero, fmt.Errorf("comparison mode must be edition or bytes")
	}
	paths := []string{reference, candidate}
	infos := make([]os.FileInfo, len(paths))
	for i, p := range paths {
		var err error
		paths[i], err = filepath.Abs(p)
		if err != nil {
			return zero, err
		}
		infos[i], err = os.Stat(paths[i])
		if err != nil || !infos[i].Mode().IsRegular() {
			return zero, fmt.Errorf("expected regular PDF file: %s", p)
		}
	}
	if os.SameFile(infos[0], infos[1]) {
		return zero, fmt.Errorf("comparison requires two distinct PDF files")
	}
	if mode != "edition" {
		ref.Reading = nil
	}
	b, err := snapshotFor(ctx, paths[1], mode)
	if err != nil {
		return zero, err
	}
	for i, want := range []string{ref.SHA256, b.SHA256} {
		got, err := fingerprint(paths[i])
		if err != nil || got != want {
			return zero, fmt.Errorf("PDF changed during comparison")
		}
	}
	return compareEvidence(mode, ref, b)
}
