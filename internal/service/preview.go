package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"io"

	"github.com/blackwell-systems/technical-book-toolkit/internal/evidence"
	"github.com/blackwell-systems/technical-book-toolkit/internal/pdfverify"
)

const MaxPreviewBytes = 1 << 20
const MaxPreviewDimension = 1600

type previewManifest struct {
	SchemaVersion int    `json:"schema_version"`
	PDFSHA256     string `json:"pdf_sha256"`
	Pages         int    `json:"pages"`
}

type RasterPage struct {
	Edition string `json:"edition"`
	Page    int    `json:"physical_page"`
	Width   int    `json:"width"`
	Height  int    `json:"height"`
	PNG     []byte `json:"png_base64"`
}

type PreviewData struct {
	Pages []RasterPage `json:"pages"`
}

// ReadPreview reads only precomputed, sealed raster pages. The trusted run
// generates them; this method never launches a PDF tool or serves a file path.
func (s *Inspection) ReadPreview(ctx context.Context, snapshot, edition string, page int) (DocumentResult[PreviewData], error) {
	var result DocumentResult[PreviewData]
	if err := s.require(ReadRasterPreview); err != nil {
		return result, err
	}
	if len(snapshot) != 64 || page < 1 || page > 100000 || (edition != "light" && edition != "dark" && edition != "both") {
		return result, ErrInvalidPage
	}
	ctx = evidence.WithReadBudget(ctx, MaxInspectionBytes)
	first, err := s.EvidenceStatus(ctx)
	if err != nil {
		return result, err
	}
	result = DocumentResult[PreviewData]{SchemaVersion: 1, Evidence: first, Status: first.Status}
	if first.Status != "current" {
		return result, nil
	}
	if snapshot != first.ReceiptSHA256 {
		return DocumentResult[PreviewData]{}, ErrStaleCursor
	}
	editions := []string{edition}
	if edition == "both" {
		editions = []string{"light", "dark"}
	}
	data := PreviewData{Pages: []RasterPage{}}
	for _, label := range editions {
		row, err := s.rasterPage(ctx, first, label, page)
		if errors.Is(err, evidence.ErrArtifactMissing) || errors.Is(err, ErrUnavailable) {
			result.Status = "unavailable"
			return result, nil
		}
		if err != nil {
			return DocumentResult[PreviewData]{}, err
		}
		data.Pages = append(data.Pages, row)
	}
	second, err := s.EvidenceStatus(ctx)
	if err != nil {
		return DocumentResult[PreviewData]{}, err
	}
	if second.Status != "current" || second.ReceiptSHA256 != snapshot {
		if second.Status == "current" {
			second.Status = "stale"
			second.Findings = append(second.Findings, "receipt changed while inspecting raster preview")
		}
		return DocumentResult[PreviewData]{SchemaVersion: 1, Evidence: evidence.BoundFindings(second), Status: second.Status}, nil
	}
	if err := ctx.Err(); err != nil {
		return DocumentResult[PreviewData]{}, err
	}
	result.Data = &data
	return result, nil
}

func (s *Inspection) rasterPage(ctx context.Context, current evidence.Result, edition string, page int) (RasterPage, error) {
	var row RasterPage
	report, pdf, err := renderedArtifact(edition)
	if err != nil {
		return row, err
	}
	raw, err := evidence.ReadVerifiedArtifact(ctx, s.root, s.run, report, current, maxReportBytes)
	if err != nil {
		return row, err
	}
	r, err := pdfverify.DecodeReport(raw)
	if err != nil {
		return row, err
	}
	if err := s.checkRecordedPDF(ctx, current, pdf, r.PDFSHA256); err != nil {
		return row, err
	}
	raw, err = evidence.ReadVerifiedArtifact(ctx, s.root, s.run, edition+"/preview.json", current, 4096)
	if err != nil {
		return row, err
	}
	var manifest previewManifest
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&manifest); err != nil {
		return row, err
	}
	if err := d.Decode(new(any)); err != io.EOF || manifest.SchemaVersion != 1 || manifest.PDFSHA256 != r.PDFSHA256 || manifest.Pages != r.Pages {
		return row, fmt.Errorf("raster manifest does not match recorded PDF")
	}
	if page > manifest.Pages {
		return row, ErrUnavailable
	}
	raw, err = evidence.ReadVerifiedArtifact(ctx, s.root, s.run, fmt.Sprintf("%s/preview/page-%d.png", edition, page), current, MaxPreviewBytes)
	if err != nil {
		return row, err
	}
	width, height, err := validateRaster(raw)
	if err != nil {
		return row, err
	}
	return RasterPage{Edition: edition, Page: page, Width: width, Height: height, PNG: raw}, ctx.Err()
}

func validateRaster(raw []byte) (int, int, error) {
	if len(raw) > MaxPreviewBytes {
		return 0, 0, ErrResponseLimit
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return 0, 0, err
	}
	if cfg.Width < 1 || cfg.Height < 1 || cfg.Width > MaxPreviewDimension || cfg.Height > MaxPreviewDimension {
		return 0, 0, ErrResponseLimit
	}
	if _, err := png.Decode(bytes.NewReader(raw)); err != nil {
		return 0, 0, err
	}
	return cfg.Width, cfg.Height, nil
}
