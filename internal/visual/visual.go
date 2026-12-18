// Package visual compares rasterized PDF pages with explicit tolerances.
package visual

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
)

type Options struct {
	DPI              int
	ChannelThreshold int
	AllowedFraction  float64
}
type Page struct {
	ReferenceSize   [2]int  `json:"reference_size"`
	CandidateSize   [2]int  `json:"candidate_size"`
	SameDimensions  bool    `json:"same_dimensions"`
	ChangedPixels   *int    `json:"changed_pixels,omitempty"`
	ChangedFraction float64 `json:"changed_fraction"`
	Page            int     `json:"page"`
	Passed          bool    `json:"passed"`
}
type Report struct {
	ReferencePages         int     `json:"reference_pages"`
	CandidatePages         int     `json:"candidate_pages"`
	DPI                    int     `json:"dpi"`
	ChannelThreshold       int     `json:"channel_threshold"`
	AllowedChangedFraction float64 `json:"allowed_changed_fraction"`
	// Scope is "full" (every page both PDFs have) or "targeted" (only
	// CheckedPages, for development: never evidence for a release or an
	// approval). A report without a scope is full.
	Scope string `json:"scope"`
	// CheckedPages lists the pages a targeted report compared, and
	// UncheckedPages counts the pages both PDFs have that it did not.
	CheckedPages   []int  `json:"checked_pages,omitempty"`
	UncheckedPages int    `json:"unchecked_pages,omitempty"`
	Pages          []Page `json:"pages"`
	Passed         bool   `json:"passed"`
}

// Scope values.
const (
	ScopeFull     = "full"
	ScopeTargeted = "targeted"
)

func (o Options) Validate() error {
	if o.DPI < 36 || o.DPI > 300 || o.ChannelThreshold < 0 || o.ChannelThreshold > 255 || math.IsNaN(o.AllowedFraction) || math.IsInf(o.AllowedFraction, 0) || o.AllowedFraction < 0 || o.AllowedFraction > 1 {
		return fmt.Errorf("invalid comparison tolerances")
	}
	return nil
}
func Compare(a, b image.Image, threshold int) Page {
	x, y := a.Bounds(), b.Bounds()
	p := Page{ReferenceSize: [2]int{x.Dx(), x.Dy()}, CandidateSize: [2]int{y.Dx(), y.Dy()}, SameDimensions: x.Size() == y.Size(), ChangedFraction: 1}
	if !p.SameDimensions || x.Empty() {
		return p
	}
	n := 0
	for j := 0; j < x.Dy(); j++ {
		for i := 0; i < x.Dx(); i++ {
			c := color.NRGBAModel.Convert(a.At(x.Min.X+i, x.Min.Y+j)).(color.NRGBA)
			d := color.NRGBAModel.Convert(b.At(y.Min.X+i, y.Min.Y+j)).(color.NRGBA)
			if abs(int(c.R)-int(d.R)) > threshold || abs(int(c.G)-int(d.G)) > threshold || abs(int(c.B)-int(d.B)) > threshold {
				n++
			}
		}
	}
	p.ChangedPixels = &n
	p.ChangedFraction = float64(n) / float64(x.Dx()*x.Dy())
	return p
}
func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

var pageNumber = regexp.MustCompile(`-(\d+)\.png$`)

func rasterize(ctx context.Context, pdf, dir string, dpi int) ([]string, error) {
	if e := os.Mkdir(dir, 0700); e != nil {
		return nil, e
	}
	cmd := exec.CommandContext(ctx, "pdftoppm", "-png", "-r", strconv.Itoa(dpi), pdf, filepath.Join(dir, "page"))
	out, e := cmd.CombinedOutput()
	if e != nil {
		return nil, fmt.Errorf("pdftoppm: %w: %s", e, out)
	}
	paths, e := filepath.Glob(filepath.Join(dir, "page-*.png"))
	if e != nil {
		return nil, e
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("no pages rasterized: %s", pdf)
	}
	nums := map[string]int{}
	for _, p := range paths {
		m := pageNumber.FindStringSubmatch(p)
		if m == nil {
			return nil, fmt.Errorf("invalid raster page name: %s", p)
		}
		n, e := strconv.Atoi(m[1])
		if e != nil {
			return nil, e
		}
		nums[p] = n
	}
	sortByPage(paths, nums)
	return paths, nil
}

func sortByPage(paths []string, nums map[string]int) {
	sort.Slice(paths, func(i, j int) bool { return nums[paths[i]] < nums[paths[j]] })
}
func readPNG(path string) (image.Image, error) {
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	cfg, e := png.DecodeConfig(f)
	if e != nil {
		return nil, e
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > 100_000_000 {
		return nil, fmt.Errorf("unsupported raster size: %s", path)
	}
	if _, e = f.Seek(0, 0); e != nil {
		return nil, e
	}
	return png.Decode(f)
}

// Method selects how PDFs rasterizes and compares: MethodRanges (the
// default) or MethodLegacy (whole-document PNG rasters compared through
// image.Image). Both give the same report.
type Method string

const (
	MethodRanges Method = "ranges"
	MethodLegacy Method = "legacy"
)

// PDFs compares every page of two PDFs with the default method.
func PDFs(ctx context.Context, reference, candidate string, o Options) (Report, error) {
	return PDFsWith(ctx, reference, candidate, o, MethodRanges)
}

// PDFsWith compares every page of two PDFs with the given method.
func PDFsWith(ctx context.Context, reference, candidate string, o Options, m Method) (Report, error) {
	switch m {
	case MethodRanges:
		return pdfsByRange(ctx, reference, candidate, o, rangePages)
	case MethodLegacy:
		return pdfsLegacy(ctx, reference, candidate, o)
	}
	return Report{}, fmt.Errorf("unknown visual method %q", m)
}

// pdfsLegacy rasterizes each whole PDF to PNG and compares the decoded
// pages through image.Image.
func pdfsLegacy(ctx context.Context, reference, candidate string, o Options) (Report, error) {
	r := Report{DPI: o.DPI, ChannelThreshold: o.ChannelThreshold, AllowedChangedFraction: o.AllowedFraction, Scope: ScopeFull, Pages: []Page{}}
	if e := o.Validate(); e != nil {
		return r, e
	}
	dir, e := os.MkdirTemp("", "booktool-visual-")
	if e != nil {
		return r, e
	}
	defer os.RemoveAll(dir)
	a, e := rasterize(ctx, reference, filepath.Join(dir, "reference"), o.DPI)
	if e != nil {
		return r, e
	}
	b, e := rasterize(ctx, candidate, filepath.Join(dir, "candidate"), o.DPI)
	if e != nil {
		return r, e
	}
	r.ReferencePages, r.CandidatePages = len(a), len(b)
	r.Passed = len(a) == len(b)
	for i := 0; i < len(a) && i < len(b); i++ {
		if e := ctx.Err(); e != nil {
			return r, e
		}
		x, e := readPNG(a[i])
		if e != nil {
			return r, e
		}
		y, e := readPNG(b[i])
		if e != nil {
			return r, e
		}
		p := Compare(x, y, o.ChannelThreshold)
		p.Page = i + 1
		p.Passed = p.SameDimensions && p.ChangedFraction <= o.AllowedFraction
		r.Passed = r.Passed && p.Passed
		r.Pages = append(r.Pages, p)
	}
	return r, nil
}
