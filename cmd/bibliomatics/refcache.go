package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"

	"github.com/blackwell-systems/bibliomatics/internal/pdfverify"
	"github.com/blackwell-systems/bibliomatics/internal/receipt"
	"github.com/blackwell-systems/bibliomatics/internal/visual"
)

// Reference caches (#54 item 3): what a comparison derives from its
// reference PDF alone, stored in a receipt store keyed by the reference's
// SHA-256, the parameters that shape it, the rasterizer or extractor
// versions and the running executable, and verified on every read.

// referenceDigests keeps a reference PDF's page raster digests at one
// resolution in a receipt store.
type referenceDigests struct {
	store  *receipt.Store
	key    receipt.Key
	errOut io.Writer
}

// referenceDigestParams shapes page digests: the resolution and the raster
// format they are computed over.
type referenceDigestParams struct {
	DPI    int
	Format string
}

func newReferenceDigests(dir, reference string, dpi int, errOut io.Writer) (*referenceDigests, error) {
	store, err := receipt.Open(dir)
	if err != nil {
		return nil, err
	}
	key, err := receipt.NewKey("reference-page-digests", referenceDigestParams{DPI: dpi, Format: "ppm-rgb8"},
		map[string]string{"reference": reference}, []string{"pdftoppm", "-v"})
	if err != nil {
		return nil, err
	}
	return &referenceDigests{store: store, key: key, errOut: errOut}, nil
}

func (r *referenceDigests) Digests() (map[int]visual.PageDigest, error) {
	var stored map[string]visual.PageDigest
	ok, err := r.store.Load(r.key, &stored)
	if errors.Is(err, receipt.ErrCorrupt) {
		fmt.Fprintln(r.errOut, "reference page digests failed verification; rasterizing the reference")
		return map[int]visual.PageDigest{}, nil
	}
	if err != nil || !ok {
		return map[int]visual.PageDigest{}, err
	}
	out := map[int]visual.PageDigest{}
	for k, v := range stored {
		n, err := strconv.Atoi(k)
		if err != nil || n < 1 {
			fmt.Fprintln(r.errOut, "reference page digests failed verification; rasterizing the reference")
			return map[int]visual.PageDigest{}, nil
		}
		out[n] = v
	}
	return out, nil
}

func (r *referenceDigests) Store(d map[int]visual.PageDigest) error {
	stored := map[string]visual.PageDigest{}
	for k, v := range d {
		stored[strconv.Itoa(k)] = v
	}
	return r.store.Save(r.key, stored)
}

// editionSnapshotParams versions the cached edition snapshot.
type editionSnapshotParams struct {
	Snapshot string
}

// cachedEditionCompare is pdf-compare --mode edition with the reference's
// snapshot read from (or stored in) a receipt store.
func cachedEditionCompare(ctx context.Context, dir, reference, candidate string, errOut io.Writer) (pdfverify.Comparison, error) {
	store, err := receipt.Open(dir)
	if err != nil {
		return pdfverify.Comparison{}, err
	}
	key, err := receipt.NewKey("edition-snapshot", editionSnapshotParams{Snapshot: "edition-1"},
		map[string]string{"reference": reference}, []string{"pdfinfo", "-v"}, []string{"pdftotext", "-v"}, []string{"qpdf", "--version"})
	if err != nil {
		return pdfverify.Comparison{}, err
	}
	var ref pdfverify.PDFEvidence
	ok, err := store.Load(key, &ref)
	switch {
	case errors.Is(err, receipt.ErrCorrupt):
		fmt.Fprintln(errOut, "pdf-compare: reference snapshot failed verification; reading the reference")
		ok = false
	case err != nil:
		return pdfverify.Comparison{}, err
	}
	if !ok {
		if ref, err = pdfverify.Snapshot(ctx, reference); err != nil {
			return pdfverify.Comparison{}, err
		}
		if err := store.Save(key, ref); err != nil {
			return pdfverify.Comparison{}, err
		}
	}
	return pdfverify.CompareWithSnapshot(ctx, reference, ref, candidate, "edition")
}
