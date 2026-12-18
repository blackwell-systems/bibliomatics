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
	"sync"
	"time"

	"github.com/blackwell-systems/bibliomatics/internal/cache"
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
	return pdfsByRangeRun(ctx, reference, candidate, o, size, refs, Parallel{})
}

// Parallel runs page ranges concurrently (#54 item 4). Each range is
// independent and the report is assembled in page order, so it is the
// sequential report whatever the order the ranges finish in.
type Parallel struct {
	// Workers is how many ranges may be rasterized and compared at once
	// (0 or 1: one at a time).
	Workers int
	// AdmitAt is the highest host memory pressure at which a second or
	// later concurrent range starts (normal or warning); one range always
	// runs, so the comparison progresses without adding memory use.
	// Critical pressure never admits one.
	AdmitAt cache.PressureLevel
	// Pressure reads host memory pressure (default: the host's signal).
	// Without a signal, ranges run one at a time.
	Pressure cache.PressureSource
	// Logs receives admission waits (nil: nowhere).
	Logs io.Writer
}

// PDFsParallel is PDFsWithReference (refs may be nil) with ranges run
// concurrently under memory admission; the report is the sequential one.
func PDFsParallel(ctx context.Context, reference, candidate string, o Options, refs ReferenceDigests, par Parallel) (Report, error) {
	return pdfsByRangeRun(ctx, reference, candidate, o, rangePages, refs, par)
}

// slots admits ranges: the first always, others only at or below admitAt.
type slots struct {
	mu       sync.Mutex
	running  int
	par      Parallel
	noSignal bool
	logged   time.Time
}

func (s *slots) acquire(ctx context.Context) error {
	for {
		s.mu.Lock()
		admit := s.running == 0
		var level cache.PressureLevel
		if !admit && !s.noSignal {
			var err error
			if level, err = s.par.Pressure.Pressure(); err != nil {
				if s.par.Logs != nil {
					fmt.Fprintf(s.par.Logs, "visual: no host memory pressure signal (%v); comparing one range at a time\n", err)
				}
				s.noSignal = true
			} else {
				admit = level <= s.par.AdmitAt && level < cache.PressureCritical
			}
		}
		if admit {
			s.running++
			s.mu.Unlock()
			return nil
		}
		if s.par.Logs != nil && !s.noSignal && (s.logged.IsZero() || time.Since(s.logged) >= cache.AdmissionLogEvery) {
			fmt.Fprintf(s.par.Logs, "visual: memory admission: a range waits at %s pressure (admits at %s)\n", level, s.par.AdmitAt)
			s.logged = time.Now()
		}
		s.mu.Unlock()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
}

func (s *slots) release() {
	s.mu.Lock()
	s.running--
	s.mu.Unlock()
}

func pdfsByRangeRun(ctx context.Context, reference, candidate string, o Options, size int, refs ReferenceDigests, par Parallel) (Report, error) {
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
	dir, err := os.MkdirTemp("", "booktool-visual-")
	if err != nil {
		return r, err
	}
	defer os.RemoveAll(dir)
	r.ReferencePages, r.CandidatePages = na, nb
	n := min(na, nb)
	var firsts []int
	for first := 1; first <= n; first += size {
		firsts = append(firsts, first)
	}
	results := make([][]Page, len(firsts))
	var mu sync.Mutex
	learned := false
	work := func(ctx context.Context, idx int) error {
		first := firsts[idx]
		last := min(first+size-1, n)
		rd, cd := filepath.Join(dir, fmt.Sprintf("r%d", first)), filepath.Join(dir, fmt.Sprintf("c%d", first))
		defer os.RemoveAll(rd)
		defer os.RemoveAll(cd)
		b, err := rasterizeRangeFn(ctx, candidate, cd, o.DPI, first, last)
		if err != nil {
			return err
		}
		// Read the candidate's pages one at a time (at most two page
		// buffers per worker), keeping only their digests.
		cands := make([]PageDigest, len(b))
		needReference := refs == nil
		for i := 0; refs != nil && i < len(b); i++ {
			y, err := readPPM(b[i])
			if err != nil {
				return err
			}
			cands[i] = digestOf(y)
			mu.Lock()
			if d, ok := known[first+i]; !ok || d != cands[i] {
				needReference = true
			}
			mu.Unlock()
		}
		pages := make([]Page, len(b))
		if !needReference {
			for i, c := range cands {
				// The candidate page's digest and size equal the reference
				// page's: the rasters are identical.
				zero := 0
				pages[i] = Page{ReferenceSize: [2]int{c.Width, c.Height}, CandidateSize: [2]int{c.Width, c.Height},
					SameDimensions: true, ChangedPixels: &zero, ChangedFraction: 0}
			}
		} else {
			a, err := rasterizeRangeFn(ctx, reference, rd, o.DPI, first, last)
			if err != nil {
				return err
			}
			for i := range a {
				x, err := readPPM(a[i])
				if err != nil {
					return err
				}
				y, err := readPPM(b[i])
				if err != nil {
					return err
				}
				pages[i] = compareRGB(x, y, o.ChannelThreshold)
				if refs != nil {
					d := digestOf(x)
					mu.Lock()
					if known[first+i] != d {
						known[first+i] = d
						learned = true
					}
					mu.Unlock()
				}
			}
		}
		for i := range pages {
			pages[i].Page = first + i
			pages[i].Passed = pages[i].SameDimensions && pages[i].ChangedFraction <= o.AllowedFraction
		}
		results[idx] = pages
		return nil
	}
	workers := max(par.Workers, 1)
	if workers == 1 {
		for idx := range firsts {
			if err := ctx.Err(); err != nil {
				return r, err
			}
			if err := work(ctx, idx); err != nil {
				return r, err
			}
		}
	} else {
		if par.Pressure == nil {
			par.Pressure = cache.HostPressure{}
		}
		admission := &slots{par: par}
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()
		next := make(chan int)
		errs := make(chan error, workers)
		var wg sync.WaitGroup
		for w := 0; w < workers; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for idx := range next {
					if err := admission.acquire(ctx); err != nil {
						errs <- err
						cancel()
						return
					}
					err := work(ctx, idx)
					admission.release()
					if err != nil {
						errs <- err
						cancel()
						return
					}
				}
			}()
		}
	feed:
		for idx := range firsts {
			select {
			case next <- idx:
			case <-ctx.Done():
				break feed
			}
		}
		close(next)
		wg.Wait()
		select {
		case err := <-errs:
			return r, err
		default:
		}
		if err := ctx.Err(); err != nil {
			return r, err
		}
	}
	r.Passed = na == nb
	for _, pages := range results {
		for _, p := range pages {
			r.Passed = r.Passed && p.Passed
			r.Pages = append(r.Pages, p)
		}
	}
	if refs != nil && learned {
		if err := refs.Store(known); err != nil {
			return r, err
		}
	}
	return r, nil
}
