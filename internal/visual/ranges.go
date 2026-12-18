package visual

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
)

// rangePages is how many pages the ranges method rasterizes at a time:
// at 96 dpi on A5 about 85 MB of scratch for both PDFs.
const rangePages = 32

var pagesLine = regexp.MustCompile(`(?m)^Pages:\s+(\d+)\s*$`)

// pageCount reads a PDF's page count with pdfinfo.
func pageCount(ctx context.Context, pdf string) (int, error) {
	cmd := exec.CommandContext(ctx, "pdfinfo", pdf)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	out, err := cmd.Output()
	if err != nil {
		return 0, fmt.Errorf("pdfinfo: %w", err)
	}
	m := pagesLine.FindSubmatch(out)
	if m == nil {
		return 0, fmt.Errorf("pdfinfo reported no page count: %s", pdf)
	}
	return strconv.Atoi(string(m[1]))
}

// rgb is one rasterized page: 8-bit RGB, row by row.
type rgb struct {
	w, h int
	pix  []byte
}

// readPPM reads a binary (P6) PPM with a maximum value of 255, as
// pdftoppm writes it.
func readPPM(path string) (rgb, error) {
	f, err := os.Open(path)
	if err != nil {
		return rgb{}, err
	}
	defer f.Close()
	r := bufio.NewReader(f)
	var fields []int
	magic, err := ppmToken(r)
	if err != nil || magic != "P6" {
		return rgb{}, fmt.Errorf("not a binary PPM: %s", path)
	}
	for len(fields) < 3 {
		tok, err := ppmToken(r)
		if err != nil {
			return rgb{}, fmt.Errorf("PPM header: %s: %w", path, err)
		}
		n, err := strconv.Atoi(tok)
		if err != nil || n < 0 {
			return rgb{}, fmt.Errorf("PPM header: %s", path)
		}
		fields = append(fields, n)
	}
	w, h, maxval := fields[0], fields[1], fields[2]
	if maxval != 255 {
		return rgb{}, fmt.Errorf("unsupported PPM maximum %d: %s", maxval, path)
	}
	if w <= 0 || h <= 0 || int64(w)*int64(h) > 100_000_000 {
		return rgb{}, fmt.Errorf("unsupported raster size: %s", path)
	}
	pix := make([]byte, w*h*3)
	if _, err := io.ReadFull(r, pix); err != nil {
		return rgb{}, fmt.Errorf("PPM data: %s: %w", path, err)
	}
	return rgb{w: w, h: h, pix: pix}, nil
}

// ppmToken reads one header token, skipping whitespace and comments; the
// single whitespace byte after the last header token is consumed.
func ppmToken(r *bufio.Reader) (string, error) {
	var b bytes.Buffer
	for {
		c, err := r.ReadByte()
		if err != nil {
			return "", err
		}
		switch {
		case c == '#' && b.Len() == 0:
			if _, err := r.ReadBytes('\n'); err != nil {
				return "", err
			}
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			if b.Len() > 0 {
				return b.String(), nil
			}
		default:
			b.WriteByte(c)
		}
	}
}

// compareRGB is Compare for two RGB rasters: the same sizes, counts and
// fraction, reading the bytes directly.
func compareRGB(a, b rgb, threshold int) Page {
	p := Page{ReferenceSize: [2]int{a.w, a.h}, CandidateSize: [2]int{b.w, b.h},
		SameDimensions: a.w == b.w && a.h == b.h, ChangedFraction: 1}
	if !p.SameDimensions || a.w == 0 || a.h == 0 {
		return p
	}
	n := 0
	for i := 0; i < len(a.pix); i += 3 {
		if abs(int(a.pix[i])-int(b.pix[i])) > threshold || abs(int(a.pix[i+1])-int(b.pix[i+1])) > threshold ||
			abs(int(a.pix[i+2])-int(b.pix[i+2])) > threshold {
			n++
		}
	}
	p.ChangedPixels = &n
	p.ChangedFraction = float64(n) / float64(a.w*a.h)
	return p
}

// rasterizeRange rasterizes pages first to last of pdf as PPM into dir and
// returns the page files in page order.
func rasterizeRange(ctx context.Context, pdf, dir string, dpi, first, last int) ([]string, error) {
	if err := os.Mkdir(dir, 0o700); err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, "pdftoppm", "-r", strconv.Itoa(dpi), "-f", strconv.Itoa(first), "-l", strconv.Itoa(last),
		pdf, filepath.Join(dir, "page"))
	if out, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("pdftoppm: %w: %s", err, out)
	}
	paths, err := filepath.Glob(filepath.Join(dir, "page-*.ppm"))
	if err != nil {
		return nil, err
	}
	nums := map[string]int{}
	for _, p := range paths {
		m := ppmNumber.FindStringSubmatch(p)
		if m == nil {
			return nil, fmt.Errorf("invalid raster page name: %s", p)
		}
		nums[p], _ = strconv.Atoi(m[1])
	}
	sortByPage(paths, nums)
	if len(paths) != last-first+1 || nums[paths[0]] != first || nums[paths[len(paths)-1]] != last {
		return nil, fmt.Errorf("pdftoppm rasterized %d of pages %d to %d of %s", len(paths), first, last, pdf)
	}
	return paths, nil
}

// rasterizeRangeFn is rasterizeRange; tests count its calls.
var rasterizeRangeFn = rasterizeRange

var ppmNumber = regexp.MustCompile(`-(\d+)\.ppm$`)

// PageDigest identifies one rasterized page: its size and the SHA-256 of
// its RGB bytes.
type PageDigest struct {
	Width  int    `json:"width"`
	Height int    `json:"height"`
	SHA256 string `json:"sha256"`
}

func digestOf(x rgb) PageDigest {
	sum := sha256.Sum256(x.pix)
	return PageDigest{Width: x.w, Height: x.h, SHA256: hex.EncodeToString(sum[:])}
}

// ReferenceDigests stores the page digests of one reference PDF at one
// resolution (with the rasterizer it was made with), so later comparisons
// need not rasterize reference pages the candidate reproduces exactly.
type ReferenceDigests interface {
	// Digests returns the known page digests (page number from 1).
	Digests() (map[int]PageDigest, error)
	// Store records the digests (known ones and new ones together).
	Store(map[int]PageDigest) error
}

// PDFsWithReference is the ranges method with the reference's page
// digests: a candidate page whose size and digest equal the reference
// page's is identical (no changed pixels at any threshold) without
// rasterizing the reference; any other page is compared from both
// rasters. The report is the one PDFs gives.
func PDFsWithReference(ctx context.Context, reference, candidate string, o Options, refs ReferenceDigests) (Report, error) {
	return pdfsByRangeWith(ctx, reference, candidate, o, rangePages, refs)
}

// pdfsByRange compares two PDFs page range by page range: each range of
// both PDFs is rasterized to uncompressed PPM, compared byte by byte and
// deleted before the next, so scratch space stays bounded. The report is
// the one pdfsLegacy gives for the same PDFs and options.
func pdfsByRange(ctx context.Context, reference, candidate string, o Options, size int) (Report, error) {
	return pdfsByRangeWith(ctx, reference, candidate, o, size, nil)
}

func pdfsByRangeWith(ctx context.Context, reference, candidate string, o Options, size int, refs ReferenceDigests) (Report, error) {
	r := Report{DPI: o.DPI, ChannelThreshold: o.ChannelThreshold, AllowedChangedFraction: o.AllowedFraction, Pages: []Page{}}
	if e := o.Validate(); e != nil {
		return r, e
	}
	na, err := pageCount(ctx, reference)
	if err != nil {
		return r, err
	}
	nb, err := pageCount(ctx, candidate)
	if err != nil {
		return r, err
	}
	for _, x := range []struct {
		n   int
		pdf string
	}{{na, reference}, {nb, candidate}} {
		if x.n == 0 {
			return r, fmt.Errorf("no pages rasterized: %s", x.pdf)
		}
	}
	known := map[int]PageDigest{}
	if refs != nil {
		if known, err = refs.Digests(); err != nil {
			return r, err
		}
	}
	learned := false
	dir, err := os.MkdirTemp("", "booktool-visual-")
	if err != nil {
		return r, err
	}
	defer os.RemoveAll(dir)
	r.ReferencePages, r.CandidatePages = na, nb
	r.Passed = na == nb
	n := min(na, nb)
	for first := 1; first <= n; first += size {
		if err := ctx.Err(); err != nil {
			return r, err
		}
		last := min(first+size-1, n)
		rd, cd := filepath.Join(dir, fmt.Sprintf("r%d", first)), filepath.Join(dir, fmt.Sprintf("c%d", first))
		b, err := rasterizeRangeFn(ctx, candidate, cd, o.DPI, first, last)
		if err != nil {
			return r, err
		}
		ys := make([]rgb, len(b))
		needReference := refs == nil
		for i := range b {
			if ys[i], err = readPPM(b[i]); err != nil {
				return r, err
			}
			if d, ok := known[first+i]; !ok || d != digestOf(ys[i]) {
				needReference = true
			}
		}
		var xs []rgb
		if needReference {
			a, err := rasterizeRangeFn(ctx, reference, rd, o.DPI, first, last)
			if err != nil {
				return r, err
			}
			xs = make([]rgb, len(a))
			for i := range a {
				if xs[i], err = readPPM(a[i]); err != nil {
					return r, err
				}
				if refs != nil {
					if d := digestOf(xs[i]); known[first+i] != d {
						known[first+i] = d
						learned = true
					}
				}
			}
		}
		for i := range ys {
			var p Page
			if xs == nil {
				// The candidate page's digest and size equal the reference
				// page's: the rasters are identical.
				zero := 0
				p = Page{ReferenceSize: [2]int{ys[i].w, ys[i].h}, CandidateSize: [2]int{ys[i].w, ys[i].h},
					SameDimensions: true, ChangedPixels: &zero, ChangedFraction: 0}
			} else {
				p = compareRGB(xs[i], ys[i], o.ChannelThreshold)
			}
			p.Page = first + i
			p.Passed = p.SameDimensions && p.ChangedFraction <= o.AllowedFraction
			r.Passed = r.Passed && p.Passed
			r.Pages = append(r.Pages, p)
		}
		if err := os.RemoveAll(rd); err != nil {
			return r, err
		}
		if err := os.RemoveAll(cd); err != nil {
			return r, err
		}
	}
	if refs != nil && learned {
		if err := refs.Store(known); err != nil {
			return r, err
		}
	}
	return r, nil
}
