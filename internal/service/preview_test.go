package service

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"io"
	"strings"
	"testing"

	"github.com/blackwell-systems/technical-book-toolkit/internal/evidence"
)

func TestRasterLimits(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 4, 8))); err != nil {
		t.Fatal(err)
	}
	raw := buf.Bytes()
	if w, h, err := validateRaster(raw); err != nil || w != 4 || h != 8 {
		t.Fatal(w, h, err)
	}
	for _, malformed := range [][]byte{[]byte("<html>not an image</html>"), raw[:len(raw)/2]} {
		if _, _, err := validateRaster(malformed); err == nil {
			t.Fatal("accepted malformed raster")
		}
	}
	buf.Reset()
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, MaxPreviewDimension+1, 1))); err != nil {
		t.Fatal(err)
	}
	if _, _, err := validateRaster(buf.Bytes()); !errors.Is(err, ErrResponseLimit) {
		t.Fatal(err)
	}
	if _, _, err := validateRaster(make([]byte, MaxPreviewBytes+1)); !errors.Is(err, ErrResponseLimit) {
		t.Fatal(err)
	}
}

func TestPreviewBoundary(t *testing.T) {
	root, s := fixture(t)
	ctx := context.Background()
	if err := evidence.Run(ctx, root, "plan.json", "run", io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	current, err := s.EvidenceStatus(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, label := range []string{"../light", "", "repeat", "light/book.pdf"} {
		if _, err := s.ReadPreview(ctx, current.ReceiptSHA256, label, 1); !errors.Is(err, ErrInvalidPage) {
			t.Fatal(label, err)
		}
	}
	if _, err := s.ReadPreview(ctx, current.ReceiptSHA256, "light", 0); !errors.Is(err, ErrInvalidPage) {
		t.Fatal(err)
	}
	if _, err := s.ReadPreview(ctx, strings.Repeat("0", 64), "light", 1); !errors.Is(err, ErrStaleCursor) {
		t.Fatal(err)
	}
	if r, err := s.ReadPreview(ctx, current.ReceiptSHA256, "both", 1); err != nil || r.Status != "unavailable" || r.Data != nil {
		t.Fatal(r, err)
	}
	denied, err := NewInspectionWithCapabilities(root, "plan.json", "run", ReadEvidence|ReadRendered)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := denied.ReadPreview(ctx, current.ReceiptSHA256, "light", 1); !errors.Is(err, ErrCapabilityDenied) {
		t.Fatal(err)
	}
}
