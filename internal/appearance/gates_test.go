package appearance

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/blackwell-systems/bibliomatics/internal/admit"
	"github.com/blackwell-systems/bibliomatics/internal/cache"
	"github.com/blackwell-systems/bibliomatics/internal/pdfverify"
)

// gateProject has a primary, four derived outputs, one separate output and
// one appearance without output, each with its partial PDF written.
func gateProject(t *testing.T) (*Config, func() map[string]*Result) {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "preflight.json"), []byte(`{"schema_version": 1, "pages": 3}`), 0o644); err != nil {
		t.Fatal(err)
	}
	c := &Config{base: root, Primary: "p", Verify: VerifyConfig{PreflightManifest: "preflight.json"}}
	methods := map[string]string{"p": "primary", "d1": "derived", "d2": "derived", "d3": "derived",
		"d4": "derived", "s": "separate", "n": "none"}
	for _, name := range []string{"p", "d1", "d2", "d3", "d4", "s", "n"} {
		c.Appearances = append(c.Appearances, Spec{Name: name, Output: name + ".pdf"})
	}
	results := func() map[string]*Result {
		rs := map[string]*Result{}
		for _, a := range c.Appearances {
			r := &Result{Name: a.Name, Output: c.Path(a.Output), Method: methods[a.Name], Gates: map[string]Gate{}}
			_ = os.Remove(r.Output)
			if r.Method != "none" {
				if err := os.WriteFile(partialPath(r.Output), []byte("%PDF-"+a.Name), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			rs[a.Name] = r
		}
		return rs
	}
	return c, results
}

// gateFakes fails the gates named in fail ("d2.edition", "s.preflight"),
// sleeps in every gate and records how many ran at once.
type gateFakes struct {
	fail    map[string]bool
	sleep   time.Duration
	mu      sync.Mutex
	running int
	most    int
	calls   []string
}

func (g *gateFakes) enter(name string) func() {
	g.mu.Lock()
	g.running++
	g.most = max(g.most, g.running)
	g.calls = append(g.calls, name)
	g.mu.Unlock()
	time.Sleep(g.sleep)
	return func() {
		g.mu.Lock()
		g.running--
		g.mu.Unlock()
	}
}

func appearanceOf(file string) string {
	return strings.TrimSuffix(filepath.Base(file), ".partial.pdf")
}

func (g *gateFakes) options(workers int, pressure cache.PressureSource) Options {
	return Options{GateWorkers: workers, Pressure: pressure,
		Preflight: func(ctx context.Context, file string, _ pdfverify.Manifest) (pdfverify.Report, error) {
			name := appearanceOf(file)
			defer g.enter(name + ".preflight")()
			if g.fail[name+".preflight"] {
				return pdfverify.Report{Findings: []pdfverify.Finding{{Rule: "pages"}, {Rule: "fonts"}}}, nil
			}
			return pdfverify.Report{Passed: true}, nil
		},
		Compare: func(ctx context.Context, reference, candidate string) (pdfverify.Comparison, error) {
			name := appearanceOf(candidate)
			defer g.enter(name + ".edition")()
			if appearanceOf(reference) != "p" {
				return pdfverify.Comparison{}, fmt.Errorf("compared with %s", reference)
			}
			if g.fail[name+".edition.error"] {
				return pdfverify.Comparison{}, errors.New("pdftotext exited 1")
			}
			if g.fail[name+".edition"] {
				return pdfverify.Comparison{Findings: []pdfverify.Finding{{Rule: "page-text"}}}, nil
			}
			return pdfverify.Comparison{Passed: true}, nil
		}}
}

func normalPressure() cache.PressureSource {
	return cache.FuncPressure(func() (cache.PressureLevel, error) { return cache.PressureNormal, nil })
}

// The gates' results and the manifest's failures are the same at every
// worker count, every gate is recorded however many fail, and a failed gate
// never stops another.
func TestGatesConcurrentEqualSequential(t *testing.T) {
	c, results := gateProject(t)
	for _, fail := range []map[string]bool{
		{},
		{"d2.edition": true},
		{"d1.edition.error": true, "s.preflight": true, "d4.preflight": true, "d4.edition": true, "p.preflight": true},
	} {
		var want []byte
		for _, workers := range []int{1, 2, 3, 8} {
			g := &gateFakes{fail: fail, sleep: 5 * time.Millisecond}
			m := &Manifest{Failures: []string{}}
			rs := results()
			gates(context.Background(), c, g.options(workers, normalPressure()), m, rs)
			m = finish(c, m, rs, time.Now())
			// 6 preflights (every output) and 4 edition comparisons.
			if len(g.calls) != 10 {
				t.Fatalf("workers %d: %d gates ran: %v", workers, len(g.calls), g.calls)
			}
			// Peak is exactly 1 sequentially and above 1 (at most workers) otherwise.
			if m.GateRun == nil || m.GateRun.Workers != workers || m.GateRun.Peak > workers ||
				(m.GateRun.Peak == 1) != (workers == 1) || g.most != m.GateRun.Peak {
				t.Fatalf("workers %d: gate run %+v", workers, m.GateRun)
			}
			for _, a := range m.Appearances {
				if a.Method == "none" {
					continue
				}
				if _, ok := a.Gates["preflight"]; !ok {
					t.Fatalf("%s: preflight not recorded", a.Name)
				}
				if _, ok := a.Gates["edition"]; !ok && a.Method == "derived" {
					t.Fatalf("%s: edition not recorded", a.Name)
				}
				for name, gate := range a.Gates {
					if strings.Contains(gate.Detail, "context") {
						t.Fatalf("%s %s stopped by another gate: %+v", a.Name, name, gate)
					}
				}
			}
			got, err := json.Marshal(struct {
				Appearances []Result
				Failures    []string
				Passed      bool
			}{m.Appearances, m.Failures, m.Passed})
			if err != nil {
				t.Fatal(err)
			}
			if want == nil {
				want = got
				// "n: no output" is always a failure; each failing gate adds one.
				if len(m.Failures) != 1+len(fail) {
					t.Fatalf("failures %v: %q", fail, m.Failures)
				}
			} else if string(got) != string(want) {
				t.Fatalf("workers %d differ from sequential:\n%s\n%s", workers, got, want)
			}
			for _, key := range []string{"gates", "d1.edition", "p.preflight"} {
				if _, ok := m.Timings[key]; !ok {
					t.Fatalf("timing %s missing: %v", key, m.Timings)
				}
			}
		}
	}
}

// The failures name the gates in appearance order and, within one
// appearance, in gate name order.
func TestGateFailuresInOrder(t *testing.T) {
	c, results := gateProject(t)
	g := &gateFakes{fail: map[string]bool{"d3.edition": true, "d3.preflight": true, "d1.edition": true, "s.preflight": true}}
	m := &Manifest{Failures: []string{}}
	rs := results()
	gates(context.Background(), c, g.options(4, normalPressure()), m, rs)
	m = finish(c, m, rs, time.Now())
	want := []string{
		"d1: edition gate failed: edition comparison with the primary: page-text",
		"d3: edition gate failed: edition comparison with the primary: page-text",
		"d3: preflight gate failed: 2 findings",
		"s: preflight gate failed: 2 findings",
		"n: no output",
	}
	if !reflect.DeepEqual(m.Failures, want) {
		t.Fatalf("failures\n%q\nwant\n%q", m.Failures, want)
	}
	// A failed gate keeps the outputs: the manifest fails and verify refuses it.
	if _, err := os.Stat(c.Path("d3.pdf")); err != nil {
		t.Fatal("output withdrawn after a failed gate")
	}
}

// Admission: a second gate starts only at or below AdmitAt and never at
// critical pressure; without a signal, gates run one at a time.
func TestGateAdmission(t *testing.T) {
	saved := admit.Poll
	admit.Poll = time.Millisecond
	t.Cleanup(func() { admit.Poll = saved })
	c, results := gateProject(t)
	level := func(l cache.PressureLevel, err error) cache.PressureSource {
		return cache.FuncPressure(func() (cache.PressureLevel, error) { return l, err })
	}
	for _, x := range []struct {
		name     string
		admitAt  cache.PressureLevel
		pressure cache.PressureSource
		most     int
	}{
		{"normal", cache.PressureNormal, level(cache.PressureNormal, nil), 3},
		{"warning, admits at normal", cache.PressureNormal, level(cache.PressureWarning, nil), 1},
		{"warning, admits at warning", cache.PressureWarning, level(cache.PressureWarning, nil), 3},
		{"critical", cache.PressureWarning, level(cache.PressureCritical, nil), 1},
		{"no signal", cache.PressureWarning, level(0, cache.ErrPressureUnavailable), 1},
	} {
		t.Run(x.name, func(t *testing.T) {
			g := &gateFakes{sleep: 20 * time.Millisecond}
			o := g.options(3, x.pressure)
			o.AdmitAt = x.admitAt
			var logs strings.Builder
			o.Log = &syncWriter{w: &logs}
			m := &Manifest{Failures: []string{}}
			rs := results()
			gates(context.Background(), c, o, m, rs)
			// Admitted: more than one at once (at most 3); otherwise exactly one.
			if (g.most > 1) != (x.most > 1) || g.most > 3 || m.GateRun.Peak != g.most || len(g.calls) != 10 {
				t.Fatalf("%d at once (peak %d), %d gates; want %d", g.most, m.GateRun.Peak, len(g.calls), x.most)
			}
			if x.most == 1 && !strings.Contains(logs.String(), "appearances: ") {
				t.Fatalf("no admission log: %q", logs.String())
			}
			for _, r := range rs {
				for name, gate := range r.Gates {
					if gate.Status != "passed" {
						t.Fatalf("%s %s: %+v", r.Name, name, gate)
					}
				}
			}
		})
	}
}

type syncWriter struct {
	mu sync.Mutex
	w  *strings.Builder
}

func (s *syncWriter) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.w.Write(p)
}

// A render cancelled while its gates run records every gate, publishes
// nothing and removes every output.
func TestGatesCancelledPublishNothing(t *testing.T) {
	c, results := gateProject(t)
	ctx, cancel := context.WithCancel(context.Background())
	g := &gateFakes{sleep: 10 * time.Millisecond}
	o := g.options(2, normalPressure())
	inner := o.Compare
	o.Compare = func(ctx context.Context, reference, candidate string) (pdfverify.Comparison, error) {
		cancel()
		return inner(ctx, reference, candidate)
	}
	m := &Manifest{Failures: []string{}}
	rs := results()
	gates(ctx, c, o, m, rs)
	m = finishGated(ctx, c, m, rs, time.Now())
	if m.Passed || !strings.HasPrefix(m.Failures[0], "interrupted before publication, nothing published") {
		t.Fatalf("%+v", m.Failures)
	}
	notRun := 0
	for _, r := range m.Appearances {
		if r.Method == "none" {
			continue
		}
		want := []string{"preflight"}
		if r.Method == "derived" {
			want = append(want, "edition")
		}
		for _, name := range want {
			gate, ok := r.Gates[name]
			if !ok {
				t.Fatalf("%s: %s gate not recorded", r.Name, name)
			}
			if gate.Detail == "not run: context canceled" {
				notRun++
			}
		}
		for _, f := range []string{r.Output, partialPath(r.Output)} {
			if _, err := os.Stat(f); err == nil {
				t.Fatalf("%s left after an interrupted render", f)
			}
		}
	}
	if notRun == 0 {
		t.Fatal("no gate was left unrun by the cancellation")
	}
}
