package units

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/blackwell-systems/bibliomatics/internal/cache"
)

func passedAssembly() *assembled {
	return &assembled{gates: map[string]string{"folios": "passed", "structure": "passed"}, seconds: map[string]float64{}}
}

// The primary's checks fail while every derived appearance, assembled
// concurrently, passes: the build fails and no output is published.
func TestPrimaryCheckFailureFailsTheBuildAndPublishesNothing(t *testing.T) {
	dir := t.TempDir()
	names := []string{"light", "dark", "sepia"}
	var partials, outs []string
	for _, n := range names {
		out := filepath.Join(dir, n+".pdf")
		partials, outs = append(partials, out+".partial"), append(outs, out)
		if err := os.WriteFile(out+".partial", []byte("%PDF-"+n), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	primary := passedAssembly()
	primary.fail("structure", errors.New("structure check failed (light): parent link"))
	built := []*assembled{primary, passedAssembly(), passedAssembly()}
	failed, err := settleAssemblies(built, make([]error, len(built)))
	if err != nil || failed != 0 {
		t.Fatalf("failed %d, err %v", failed, err)
	}
	if err := publishOutputs(partials, outs, built[failed].failed); err != nil {
		t.Fatal(err)
	}
	for i := range names {
		for _, p := range []string{partials[i], outs[i]} {
			if _, err := os.Stat(p); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("%s exists after a failed build", p)
			}
		}
	}
	// A derived failure fails the build too; an error anywhere is an error.
	built = []*assembled{passedAssembly(), passedAssembly(), passedAssembly()}
	built[2].fail("sentinel_scan", errors.New("sentinel_scan: sepia: 1 sentinel colours printed"))
	if failed, err := settleAssemblies(built, make([]error, 3)); err != nil || failed != 2 {
		t.Fatalf("failed %d, err %v", failed, err)
	}
	errs := []error{nil, errors.New("assembly dark: qpdf"), nil}
	if _, err := settleAssemblies(built, errs); err == nil {
		t.Fatal("an assembly error did not fail the build")
	}
	if _, err := settleAssemblies([]*assembled{passedAssembly(), nil}, make([]error, 2)); err == nil {
		t.Fatal("a missing assembly did not fail the build")
	}
	// Every appearance passed: every partial output is published.
	for i := range names {
		if err := os.WriteFile(partials[i], []byte("%PDF-"+names[i]), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if failed, err := settleAssemblies([]*assembled{passedAssembly(), passedAssembly(), passedAssembly()}, make([]error, 3)); err != nil || failed != -1 {
		t.Fatalf("failed %d, err %v", failed, err)
	}
	if err := publishOutputs(partials, outs, nil); err != nil {
		t.Fatal(err)
	}
	for i, n := range names {
		if b, err := os.ReadFile(outs[i]); err != nil || string(b) != "%PDF-"+n {
			t.Fatalf("%s: %q %v", outs[i], b, err)
		}
	}
}

// Every failed gate is recorded; the first in check order is the failure.
func TestEveryFailedGateIsRecorded(t *testing.T) {
	a := passedAssembly()
	a.fail("folios", errors.New("folios: light: page 3"))
	a.fail("structure", errors.New("structure check failed (light): parent link"))
	if a.failedGate != "folios" || a.gates["structure"] != "failed: structure check failed (light): parent link" ||
		a.gates["folios"] != "failed: folios: light: page 3" {
		t.Fatalf("%+v", a)
	}
}

func TestAssemblySlotsLimitAndMemoryAdmission(t *testing.T) {
	// At most limit at once.
	s := newAssemblySlots(2, false, nil)
	var now, peak atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := s.acquire(context.Background()); err != nil {
				t.Error(err)
				return
			}
			n := now.Add(1)
			for {
				p := peak.Load()
				if n <= p || peak.CompareAndSwap(p, n) {
					break
				}
			}
			time.Sleep(5 * time.Millisecond)
			now.Add(-1)
			s.release()
		}()
	}
	wg.Wait()
	if peak.Load() != 2 {
		t.Fatalf("peak %d, want 2", peak.Load())
	}
	// Memory sensitive: one assembly runs under any pressure; a second
	// waits for normal pressure.
	var level atomic.Int32
	level.Store(int32(cache.PressureWarning))
	m := newAssemblySlots(4, true, cache.FuncPressure(func() (cache.PressureLevel, error) {
		return cache.PressureLevel(level.Load()), nil
	}))
	m.poll = time.Millisecond
	if err := m.acquire(context.Background()); err != nil {
		t.Fatal(err)
	}
	got := make(chan error, 1)
	go func() { got <- m.acquire(context.Background()) }()
	select {
	case err := <-got:
		t.Fatalf("second assembly admitted under warning pressure: %v", err)
	case <-time.After(30 * time.Millisecond):
	}
	level.Store(int32(cache.PressureNormal))
	if err := <-got; err != nil {
		t.Fatal(err)
	}
	// No pressure signal: a memory-sensitive second assembly is refused;
	// a timeout refuses it too.
	u := newAssemblySlots(4, true, cache.FuncPressure(func() (cache.PressureLevel, error) {
		return 0, cache.ErrPressureUnavailable
	}))
	_ = u.acquire(context.Background())
	if err := u.acquire(context.Background()); !errors.Is(err, cache.ErrPressureUnavailable) {
		t.Fatalf("unavailable pressure: %v", err)
	}
	w := newAssemblySlots(4, true, cache.FuncPressure(func() (cache.PressureLevel, error) { return cache.PressureCritical, nil }))
	w.poll, w.timeout = time.Millisecond, 10*time.Millisecond
	_ = w.acquire(context.Background())
	if err := w.acquire(context.Background()); err == nil {
		t.Fatal("admitted under critical pressure")
	}
}

func TestAssemblyWorkersDefaultAndBounds(t *testing.T) {
	r := RenderConfig{ViewerLib: "v", Browser: "b", Cache: "c", Output: "o.pdf", Port: 14571}
	if err := r.defaults(false); err != nil || r.AssemblyWorkers < 1 || r.AssemblyWorkers > 4 {
		t.Fatalf("default %d, %v", r.AssemblyWorkers, err)
	}
	r.AssemblyWorkers = 17
	if err := r.defaults(false); err == nil {
		t.Fatal("accepted 17 assembly workers")
	}
}

// A wait on memory pressure is logged and recorded; admit_at warning admits
// at warning pressure but still waits at critical.
func TestAssemblySlotsLogWaitsAndAdmitAtWarning(t *testing.T) {
	var level atomic.Int32
	level.Store(int32(cache.PressureWarning))
	var logs strings.Builder
	var mu sync.Mutex
	s := newAssemblySlots(4, true, cache.FuncPressure(func() (cache.PressureLevel, error) {
		return cache.PressureLevel(level.Load()), nil
	}))
	s.poll, s.logs = time.Millisecond, writerFunc(func(p []byte) (int, error) { mu.Lock(); defer mu.Unlock(); return logs.Write(p) })
	_ = s.acquire(context.Background())
	got := make(chan error, 1)
	go func() { got <- s.acquire(context.Background()) }()
	time.Sleep(20 * time.Millisecond)
	level.Store(int32(cache.PressureNormal))
	if err := <-got; err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	text := logs.String()
	mu.Unlock()
	if !strings.Contains(text, "memory admission: assembly waiting at warning pressure (admits at normal), 0s elapsed, gives up at 30m0s") ||
		!strings.Contains(text, "memory admission: assembly admitted at normal pressure after") || s.waited <= 0 {
		t.Fatalf("%q, waited %s", text, s.waited)
	}
	w := newAssemblySlots(4, true, cache.FuncPressure(func() (cache.PressureLevel, error) { return cache.PressureWarning, nil }))
	w.admitAt = cache.PressureWarning
	_ = w.acquire(context.Background())
	if err := w.acquire(context.Background()); err != nil || w.waited != 0 {
		t.Fatal("admit_at warning waited at warning pressure", err, w.waited)
	}
	c := newAssemblySlots(4, true, cache.FuncPressure(func() (cache.PressureLevel, error) { return cache.PressureCritical, nil }))
	c.admitAt, c.poll, c.timeout = cache.PressureWarning, time.Millisecond, 10*time.Millisecond
	_ = c.acquire(context.Background())
	if err := c.acquire(context.Background()); err == nil {
		t.Fatal("admit_at warning admitted at critical pressure")
	}
	r := RenderConfig{ViewerLib: "v", Browser: "b", Cache: "c", Output: "o.pdf", Port: 14571, MemoryAdmitAt: "critical"}
	if err := r.defaults(false); err == nil {
		t.Fatal("accepted memory_admit_at critical")
	}
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }
