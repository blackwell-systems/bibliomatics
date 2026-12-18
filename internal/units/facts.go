package units

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// unitFacts is the record kept beside a unit render (factsPath) of what
// inspecting it reads: its page count and the page of every named
// destination. It is keyed by the PDF's SHA-256, the version of the qpdf
// that read the PDF and its own schema; a record that does not match all
// three is derived again from the PDF and replaced.
type unitFacts struct {
	SchemaVersion int            `json:"schema_version"`
	PDFSHA256     string         `json:"pdf_sha256"`
	QPDF          string         `json:"qpdf"`
	Pages         int            `json:"pages"`
	Destinations  map[string]int `json:"destinations"` // name -> page (0-based)
}

const unitFactsSchema = 1

func factsPath(pdf string) string { return pdf + ".facts.json" }

// qpdfVersion is the first line of qpdf --version.
func qpdfVersion() (string, error) {
	out, err := exec.Command("qpdf", "--version").Output()
	if err != nil {
		return "", fmt.Errorf("qpdf: %w", err)
	}
	line, _, _ := strings.Cut(string(out), "\n")
	return strings.TrimSpace(line), nil
}

// loadUnitFacts returns a unit render's facts from its record when the
// record matches the PDF's digest, qpdf and the schema, and otherwise
// derives them from the PDF and writes the record. reused reports which.
func loadUnitFacts(pdf, qpdf string) (facts *unitFacts, reused bool, err error) {
	sum, err := fileSHA(pdf)
	if err != nil {
		return nil, false, err
	}
	if b, err := os.ReadFile(factsPath(pdf)); err == nil {
		var f unitFacts
		if json.Unmarshal(b, &f) == nil && f.SchemaVersion == unitFactsSchema && f.PDFSHA256 == sum &&
			f.QPDF == qpdf && f.Pages > 0 && f.Destinations != nil {
			return &f, true, nil
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, false, err
	}
	g, err := loadGraph(pdf)
	if err != nil {
		return nil, false, err
	}
	dests, err := unitDestinations(g)
	if err != nil {
		return nil, false, err
	}
	f := &unitFacts{SchemaVersion: unitFactsSchema, PDFSHA256: sum, QPDF: qpdf, Pages: len(g.pages),
		Destinations: make(map[string]int, len(dests))}
	for name, d := range dests {
		f.Destinations[name] = d.page
	}
	b, err := json.Marshal(f)
	if err != nil {
		return nil, false, err
	}
	tmp := factsPath(pdf) + ".partial"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o644); err != nil {
		return nil, false, err
	}
	if err := os.Rename(tmp, factsPath(pdf)); err != nil {
		return nil, false, err
	}
	return f, false, nil
}
