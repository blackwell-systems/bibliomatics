package service

import (
	"context"
	"fmt"
	"sort"

	"github.com/blackwell-systems/bibliomatics/internal/evidence"
	"github.com/blackwell-systems/bibliomatics/internal/pdfverify"
)

type PrintedDestination struct {
	Name         string `json:"name"`
	PhysicalPage int    `json:"physical_page,omitempty"`
	SourceAnchor string `json:"source_anchor,omitempty"`
}

type PrintIndexRow struct {
	Term         string               `json:"term"`
	IndexPage    int                  `json:"index_physical_page"`
	Column       int                  `json:"column"`
	Expected     []int                `json:"expected_printed_labels"`
	Actual       []int                `json:"actual_printed_labels"`
	Passed       bool                 `json:"passed"`
	PDFSHA256    string               `json:"pdf_sha256"`
	Destinations []PrintedDestination `json:"destinations"`
}

type PDFDestinationRow struct {
	Name         string `json:"name"`
	PhysicalPage int    `json:"physical_page"`
	PDFSHA256    string `json:"pdf_sha256"`
}

type EditionPageRow struct {
	PhysicalPage int                     `json:"physical_page"`
	Reference    *pdfverify.PageEvidence `json:"light,omitempty"`
	Candidate    *pdfverify.PageEvidence `json:"dark,omitempty"`
	LightSHA256  string                  `json:"light_sha256"`
	DarkSHA256   string                  `json:"dark_sha256"`
	ReportPassed bool                    `json:"report_passed"`
	ByteEqual    bool                    `json:"byte_equal"`
}

// Fixed layout conventions are an initial supported profile, not arbitrary
// PDF file selection. Only operator-sealed light/dark reports are exposed.
func renderedArtifact(edition string) (string, string, error) {
	switch edition {
	case "light", "dark":
		return "pdf-" + edition + ".json", edition + "/book.pdf", nil
	default:
		return "", "", ErrInvalidPage
	}
}

func (s *Inspection) checkRecordedPDF(ctx context.Context, current evidence.Result, name, digest string) error {
	want, err := evidence.RecordedArtifactDigest(ctx, s.root, s.run, name, current)
	if err != nil {
		return err
	}
	if want != digest {
		return fmt.Errorf("recorded PDF report digest does not match sealed artifact")
	}
	return nil
}

// Preserve unresolved source IDs without inventing a physical page. Only
// resolved renderer names are used for physical-page lookups.
func printedDestinations(mode string, entry pdfverify.IndexEntry, row pdfverify.IndexResult, pages map[string]int) []PrintedDestination {
	out := make([]PrintedDestination, 0, len(entry.Destinations))
	for i, target := range entry.Destinations {
		if mode == "source-anchor" {
			d := PrintedDestination{SourceAnchor: target}
			if len(row.ResolvedDestinations) == len(entry.Destinations) {
				d.Name = row.ResolvedDestinations[i]
				d.PhysicalPage = pages[d.Name]
			}
			out = append(out, d)
		} else {
			out = append(out, PrintedDestination{Name: target, PhysicalPage: pages[target]})
		}
	}
	return out
}

func (s *Inspection) PrintIndex(ctx context.Context, req ReportRequest) (ReportPage[PrintIndexRow], error) {
	if err := s.require(ReadRendered); err != nil {
		return ReportPage[PrintIndexRow]{}, err
	}
	report, pdf, err := renderedArtifact(req.Filter)
	if err != nil {
		return ReportPage[PrintIndexRow]{}, err
	}
	return reportPageVerified(ctx, s, req, report, "pdf-index", func(ctx context.Context, current evidence.Result, raw []byte) ([]PrintIndexRow, error) {
		r, err := pdfverify.DecodeReport(raw)
		if err != nil {
			return nil, err
		}
		if err := s.checkRecordedPDF(ctx, current, pdf, r.PDFSHA256); err != nil {
			return nil, err
		}
		if len(r.Index) > 100000 {
			return nil, ErrResponseLimit
		}
		rows := make([]PrintIndexRow, 0, len(r.Index))
		for i, row := range r.Index {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			dests := printedDestinations(r.Expectations.PrintIndex.DestinationMode, r.Expectations.PrintIndex.Entries[i], row, r.Destinations)
			rows = append(rows, PrintIndexRow{Term: row.Term, IndexPage: row.Page, Column: row.Column, Expected: row.Expected, Actual: row.Actual, Passed: row.Passed, PDFSHA256: r.PDFSHA256, Destinations: dests})
		}
		return rows, nil
	}, func(PrintIndexRow) bool { return true })
}

func (s *Inspection) PDFDestinations(ctx context.Context, req ReportRequest) (ReportPage[PDFDestinationRow], error) {
	if err := s.require(ReadRendered); err != nil {
		return ReportPage[PDFDestinationRow]{}, err
	}
	report, pdf, err := renderedArtifact(req.Filter)
	if err != nil {
		return ReportPage[PDFDestinationRow]{}, err
	}
	return reportPageVerified(ctx, s, req, report, "pdf-destinations", func(ctx context.Context, current evidence.Result, raw []byte) ([]PDFDestinationRow, error) {
		r, err := pdfverify.DecodeReport(raw)
		if err != nil {
			return nil, err
		}
		if err := s.checkRecordedPDF(ctx, current, pdf, r.PDFSHA256); err != nil {
			return nil, err
		}
		if len(r.Destinations) > 100000 {
			return nil, ErrResponseLimit
		}
		rows := make([]PDFDestinationRow, 0, len(r.Destinations))
		for name, page := range r.Destinations {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			rows = append(rows, PDFDestinationRow{Name: name, PhysicalPage: page, PDFSHA256: r.PDFSHA256})
		}
		sort.Slice(rows, func(i, j int) bool { return rows[i].Name < rows[j].Name })
		return rows, nil
	}, func(PDFDestinationRow) bool { return true })
}

func (s *Inspection) EditionPages(ctx context.Context, req ReportRequest) (ReportPage[EditionPageRow], error) {
	if err := s.require(ReadRendered); err != nil {
		return ReportPage[EditionPageRow]{}, err
	}
	if req.Filter != "" {
		return ReportPage[EditionPageRow]{}, ErrInvalidPage
	}
	return reportPageVerified(ctx, s, req, "edition-comparison.json", "pdf-comparison", func(ctx context.Context, current evidence.Result, raw []byte) ([]EditionPageRow, error) {
		r, err := pdfverify.DecodeComparison(raw)
		if err != nil {
			return nil, err
		}
		if r.Mode != "edition" {
			return nil, fmt.Errorf("expected recorded edition comparison")
		}
		if err := s.checkRecordedPDF(ctx, current, "light/book.pdf", r.Reference.SHA256); err != nil {
			return nil, err
		}
		if err := s.checkRecordedPDF(ctx, current, "dark/book.pdf", r.Candidate.SHA256); err != nil {
			return nil, err
		}
		rows := make([]EditionPageRow, 0, max(len(r.Reference.Pages), len(r.Candidate.Pages)))
		for i := range cap(rows) {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			row := EditionPageRow{PhysicalPage: i + 1, LightSHA256: r.Reference.SHA256, DarkSHA256: r.Candidate.SHA256, ReportPassed: r.Passed, ByteEqual: r.ByteEqual}
			if i < len(r.Reference.Pages) {
				row.Reference = &r.Reference.Pages[i]
			}
			if i < len(r.Candidate.Pages) {
				row.Candidate = &r.Candidate.Pages[i]
			}
			rows = append(rows, row)
		}
		return rows, nil
	}, func(EditionPageRow) bool { return true })
}
