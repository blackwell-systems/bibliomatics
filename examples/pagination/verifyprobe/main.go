// Command verifyprobe measures where publication verification spends its
// time on two PDFs of one edition (a reference and a candidate): the
// visual comparison (rasterizing each PDF, decoding and comparing pages),
// the edition comparison (text and destination extraction, comparison),
// the preflight's extraction tools and the object graph extraction, and
// tries bounded parallel rasterization and comparison and a direct-pixel
// compare, checking that every per-page verdict equals the sequential
// path. Research tool for docs/architecture/verification-performance-design.md;
// run it on a hosted runner (.github/workflows/driver-spike.yml).
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/blackwell-systems/bibliomatics/internal/pdfverify"
	"github.com/blackwell-systems/bibliomatics/internal/visual"
)

type step struct {
	Seconds  float64 `json:"seconds"`
	MaxRSSKB int64   `json:"max_rss_kib,omitempty"`
	Detail   string  `json:"detail,omitempty"`
}

func main() {
	ref := flag.String("reference", "", "reference PDF")
	cand := flag.String("candidate", "", "candidate PDF")
	dpi := flag.Int("dpi", 96, "raster resolution")
	threshold := flag.Int("threshold", 0, "channel threshold")
	workers := flag.String("workers", "1,2,4", "worker counts to try for parallel rasterization and comparison")
	work := flag.String("work", "", "scratch directory")
	report := flag.String("report", "", "JSON report")
	flag.Parse()
	if *ref == "" || *cand == "" || *work == "" || *report == "" {
		fail(fmt.Errorf("--reference, --candidate, --work and --report are required"))
	}
	ctx := context.Background()
	out := map[string]any{"dpi": *dpi, "cpus": runtime.NumCPU()}
	steps := map[string]step{}

	// Visual, sequential, as visual.PDFs does: whole-document pdftoppm PNG
	// for each PDF, then decode and compare page by page.
	refDir, candDir := filepath.Join(*work, "ref"), filepath.Join(*work, "cand")
	steps["visual.rasterize_reference"] = timedCmd("pdftoppm", "-png", "-r", strconv.Itoa(*dpi), *ref, filepath.Join(must(mkdir(refDir)), "page"))
	steps["visual.rasterize_candidate"] = timedCmd("pdftoppm", "-png", "-r", strconv.Itoa(*dpi), *cand, filepath.Join(must(mkdir(candDir)), "page"))
	a, b := pages(refDir), pages(candDir)
	out["pages"] = []int{len(a), len(b)}
	n := min(len(a), len(b))
	var decode, compare, direct time.Duration
	baseline := make([]int, n)
	mismatch := 0
	for i := 0; i < n; i++ {
		t := time.Now()
		x, y := readPNG(a[i]), readPNG(b[i])
		decode += time.Since(t)
		t = time.Now()
		p := visual.Compare(x, y, *threshold)
		compare += time.Since(t)
		baseline[i] = changed(p)
		t = time.Now()
		if d := directChanged(x, y, *threshold); d != baseline[i] {
			mismatch++
		}
		direct += time.Since(t)
	}
	steps["visual.decode"] = step{Seconds: decode.Seconds()}
	steps["visual.compare"] = step{Seconds: compare.Seconds()}
	steps["visual.compare_direct_pixels"] = step{Seconds: direct.Seconds(), Detail: fmt.Sprintf("%d pages differ from visual.Compare", mismatch)}

	// Rasterization formats: PNG against uncompressed PPM on the first pages.
	first := strconv.Itoa(min(100, n))
	steps["format.png_first_pages"] = timedCmd("pdftoppm", "-png", "-r", strconv.Itoa(*dpi), "-f", "1", "-l", first, *ref, filepath.Join(must(mkdir(filepath.Join(*work, "fmt-png"))), "p"))
	steps["format.ppm_first_pages"] = timedCmd("pdftoppm", "-r", strconv.Itoa(*dpi), "-f", "1", "-l", first, *ref, filepath.Join(must(mkdir(filepath.Join(*work, "fmt-ppm"))), "p"))

	// Parallel: page ranges across bounded workers, rasterizing both PDFs
	// range by range and comparing concurrently; verdicts must equal the
	// sequential baseline.
	parallel := map[string]any{}
	for _, w := range strings.Split(*workers, ",") {
		k, err := strconv.Atoi(w)
		if err != nil || k < 1 {
			continue
		}
		parallel[w] = runParallel(*ref, *cand, *dpi, *threshold, k, n, baseline, filepath.Join(*work, "par-"+w))
	}
	out["parallel"] = parallel

	// Edition comparison: snapshots (pdfinfo, pdfinfo -dests, pdftotext
	// -bbox) and the comparison of evidence.
	t := time.Now()
	refEvidence, err := pdfverify.Snapshot(ctx, *ref)
	steps["edition.snapshot_reference"] = step{Seconds: time.Since(t).Seconds(), Detail: errText(err)}
	t = time.Now()
	_, err = pdfverify.Snapshot(ctx, *cand)
	steps["edition.snapshot_candidate"] = step{Seconds: time.Since(t).Seconds(), Detail: errText(err)}
	t = time.Now()
	_, err = pdfverify.CompareWithSnapshot(ctx, *ref, refEvidence, *cand, "edition")
	steps["edition.compare_with_reference_snapshot"] = step{Seconds: time.Since(t).Seconds(), Detail: errText(err)}
	t = time.Now()
	_, err = pdfverify.Compare(ctx, *ref, *cand, "edition")
	steps["edition.compare_uncached"] = step{Seconds: time.Since(t).Seconds(), Detail: errText(err)}

	// The extraction tools a preflight and an object comparison run.
	steps["tools.pdfinfo"] = timedCmd("pdfinfo", *cand)
	steps["tools.pdfinfo_dests"] = timedCmd("sh", "-c", `pdfinfo -dests "$1" > /dev/null`, "sh", *cand)
	steps["tools.pdftotext_bbox"] = timedCmd("pdftotext", "-cropbox", "-bbox", "-enc", "UTF-8", *cand, os.DevNull)
	steps["tools.pdffonts"] = timedCmd("sh", "-c", `pdffonts "$1" > /dev/null`, "sh", *cand)
	steps["tools.qpdf_json_pages"] = timedCmd("sh", "-c", `qpdf --json=2 --json-key=pages --json-key=qpdf --json-stream-data=none "$1" > /dev/null`, "sh", *cand)
	steps["tools.qpdf_json_objects"] = timedCmd("sh", "-c", `qpdf --json=2 --json-key=qpdf --json-stream-data=inline "$1" > /dev/null`, "sh", *cand)
	out["steps"] = steps
	data, _ := json.MarshalIndent(out, "", "  ")
	if err := os.WriteFile(*report, append(data, '\n'), 0o644); err != nil {
		fail(err)
	}
}

func runParallel(ref, cand string, dpi, threshold, workers, n int, baseline []int, dir string) map[string]any {
	type job struct{ first, last int }
	var jobs []job
	per := (n + workers*4 - 1) / (workers * 4) // a few ranges per worker
	for f := 1; f <= n; f += per {
		jobs = append(jobs, job{f, min(f+per-1, n)})
	}
	queue := make(chan job)
	verdicts := make([]int, n)
	var mu sync.Mutex
	var maxRSS int64
	var raster, compare time.Duration
	began := time.Now()
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			for j := range queue {
				d := filepath.Join(dir, fmt.Sprintf("w%d-%d", w, j.first))
				var rs, cs []string
				t := time.Now()
				for i, pdf := range []string{ref, cand} {
					sub := filepath.Join(must(mkdir(filepath.Join(d, strconv.Itoa(i)))), "p")
					s := timedCmd("pdftoppm", "-png", "-r", strconv.Itoa(dpi), "-f", strconv.Itoa(j.first), "-l", strconv.Itoa(j.last), pdf, sub)
					mu.Lock()
					maxRSS = max(maxRSS, s.MaxRSSKB)
					mu.Unlock()
					if i == 0 {
						rs = pages(filepath.Dir(sub))
					} else {
						cs = pages(filepath.Dir(sub))
					}
				}
				rt := time.Since(t)
				t = time.Now()
				for k := range rs {
					x, y := readPNG(rs[k]), readPNG(cs[k])
					verdicts[j.first-1+k] = changed(visual.Compare(x, y, threshold))
				}
				ct := time.Since(t)
				_ = os.RemoveAll(d)
				mu.Lock()
				raster += rt
				compare += ct
				mu.Unlock()
			}
		}(w)
	}
	for _, j := range jobs {
		queue <- j
	}
	close(queue)
	wg.Wait()
	same := 0
	for i := range verdicts {
		if verdicts[i] == baseline[i] {
			same++
		}
	}
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	return map[string]any{"wall_seconds": time.Since(began).Seconds(), "raster_worker_seconds": raster.Seconds(),
		"compare_worker_seconds": compare.Seconds(), "ranges": len(jobs), "pages_equal_to_sequential": same, "pages": n,
		"max_pdftoppm_rss_kib": maxRSS, "go_sys_bytes": ms.Sys}
}

func changed(p visual.Page) int {
	if p.ChangedPixels == nil {
		return -1
	}
	return *p.ChangedPixels
}

// directChanged counts changed pixels reading pixel buffers directly when
// both images are 8-bit RGBA or NRGBA (what PNG decoding gives for these
// pages), and falls back to visual.Compare otherwise.
func directChanged(a, b image.Image, threshold int) int {
	pix := func(img image.Image) ([]uint8, int, bool) {
		switch m := img.(type) {
		case *image.NRGBA:
			return m.Pix, m.Stride, true
		case *image.RGBA:
			opaque := true
			for i := 3; i < len(m.Pix); i += 4 {
				if m.Pix[i] != 255 {
					opaque = false
					break
				}
			}
			return m.Pix, m.Stride, opaque
		}
		return nil, 0, false
	}
	pa, sa, okA := pix(a)
	pb, sb, okB := pix(b)
	if !okA || !okB || a.Bounds().Size() != b.Bounds().Size() {
		return changed(visual.Compare(a, b, threshold))
	}
	w, h := a.Bounds().Dx(), a.Bounds().Dy()
	n := 0
	for y := 0; y < h; y++ {
		ra, rb := pa[y*sa:y*sa+w*4], pb[y*sb:y*sb+w*4]
		for x := 0; x < w*4; x += 4 {
			if absInt(int(ra[x])-int(rb[x])) > threshold || absInt(int(ra[x+1])-int(rb[x+1])) > threshold ||
				absInt(int(ra[x+2])-int(rb[x+2])) > threshold {
				n++
			}
		}
	}
	return n
}

func absInt(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func timedCmd(name string, args ...string) step {
	t := time.Now()
	cmd := exec.Command(name, args...)
	out, err := cmd.CombinedOutput()
	s := step{Seconds: time.Since(t).Seconds()}
	if cmd.ProcessState != nil {
		if ru, ok := cmd.ProcessState.SysUsage().(*syscall.Rusage); ok {
			s.MaxRSSKB = int64(ru.Maxrss)
			if runtime.GOOS == "darwin" {
				s.MaxRSSKB /= 1024
			}
		}
	}
	if err != nil {
		s.Detail = fmt.Sprintf("%v: %.200s", err, out)
	}
	return s
}

func pages(dir string) []string {
	paths, err := filepath.Glob(filepath.Join(dir, "*.png"))
	if err != nil {
		fail(err)
	}
	num := func(p string) int {
		base := strings.TrimSuffix(filepath.Base(p), ".png")
		i := strings.LastIndexByte(base, '-')
		n, _ := strconv.Atoi(base[i+1:])
		return n
	}
	sort.Slice(paths, func(i, j int) bool { return num(paths[i]) < num(paths[j]) })
	return paths
}

func readPNG(path string) image.Image {
	f, err := os.Open(path)
	if err != nil {
		fail(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		fail(err)
	}
	return img
}

func mkdir(dir string) (string, error) { return dir, os.MkdirAll(dir, 0o755) }

func must(s string, err error) string {
	if err != nil {
		fail(err)
	}
	return s
}

func errText(err error) string {
	if err != nil {
		return err.Error()
	}
	return ""
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "verifyprobe:", err)
	os.Exit(1)
}
