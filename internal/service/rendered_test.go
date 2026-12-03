package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/blackwell-systems/technical-book-toolkit/internal/evidence"
)

func TestRenderedInspectionBoundaries(t *testing.T) {
	root, s := fixture(t)
	ctx := context.Background()
	if err := evidence.Run(ctx, root, "plan.json", "run", io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	current, err := s.EvidenceStatus(ctx)
	if err != nil || current.Status != "current" {
		t.Fatal(current, err)
	}
	hash := sha256.Sum256([]byte("verified"))
	if err := s.checkRecordedPDF(ctx, current, "marker", hex.EncodeToString(hash[:])); err != nil {
		t.Fatal(err)
	}
	if err := s.checkRecordedPDF(ctx, current, "marker", strings.Repeat("0", 64)); err == nil {
		t.Fatal("accepted mismatched report digest")
	}
	if err := s.checkRecordedPDF(ctx, current, "missing", hex.EncodeToString(hash[:])); !errors.Is(err, evidence.ErrArtifactMissing) {
		t.Fatal(err)
	}
	if p, err := s.PrintIndex(ctx, ReportRequest{Filter: "light"}); err != nil || p.Status != "unavailable" || len(p.Rows) != 0 {
		t.Fatal(p, err)
	}
	if p, err := s.PDFDestinations(ctx, ReportRequest{Filter: "dark"}); err != nil || p.Status != "unavailable" || len(p.Rows) != 0 {
		t.Fatal(p, err)
	}
	if p, err := s.EditionPages(ctx, ReportRequest{}); err != nil || p.Status != "unavailable" || len(p.Rows) != 0 {
		t.Fatal(p, err)
	}
	for _, label := range []string{"", "../light", "LIGHT", "light/book.pdf"} {
		if _, err := s.PrintIndex(ctx, ReportRequest{Filter: label}); !errors.Is(err, ErrInvalidPage) {
			t.Fatal(label, err)
		}
	}
	denied, err := NewInspectionWithCapabilities(root, "plan.json", "run", ReadEvidence)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := denied.EditionPages(ctx, ReportRequest{}); !errors.Is(err, ErrCapabilityDenied) {
		t.Fatal(err)
	}
}
