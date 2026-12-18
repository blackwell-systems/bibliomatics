package admit

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/blackwell-systems/bibliomatics/internal/cache"
)

func level(l cache.PressureLevel, err error) cache.PressureSource {
	return cache.FuncPressure(func() (cache.PressureLevel, error) { return l, err })
}

func TestAdmission(t *testing.T) {
	saved := Poll
	Poll = time.Millisecond
	t.Cleanup(func() { Poll = saved })
	for _, c := range []struct {
		name   string
		slots  *Slots
		second bool
		log    string
	}{
		{"normal", &Slots{Pressure: level(cache.PressureNormal, nil)}, true, ""},
		{"warning, admits at normal", &Slots{Pressure: level(cache.PressureWarning, nil)}, false, "a gate waits at warning pressure"},
		{"warning, admits at warning", &Slots{AdmitAt: cache.PressureWarning, Pressure: level(cache.PressureWarning, nil)}, true, ""},
		{"critical", &Slots{AdmitAt: cache.PressureWarning, Pressure: level(cache.PressureCritical, nil)}, false, "waits at critical"},
		{"no signal", &Slots{Pressure: level(0, cache.ErrPressureUnavailable)}, false, "running one gate at a time"},
	} {
		t.Run(c.name, func(t *testing.T) {
			var logs bytes.Buffer
			c.slots.Logs, c.slots.Name, c.slots.Task = &logs, "test", "gate"
			// The first task always starts, whatever the pressure.
			if err := c.slots.Acquire(context.Background()); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
			defer cancel()
			err := c.slots.Acquire(ctx)
			if c.second != (err == nil) {
				t.Fatalf("second task admitted: %v", err)
			}
			if !c.second && !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("waiting task returned %v", err)
			}
			if want := map[bool]int{true: 2, false: 1}[c.second]; c.slots.Peak() != want {
				t.Fatalf("peak %d, want %d", c.slots.Peak(), want)
			}
			if !strings.Contains(logs.String(), c.log) {
				t.Fatalf("log %q lacks %q", logs.String(), c.log)
			}
			if !c.second && c.slots.Waited() <= 0 {
				t.Fatal("no wait recorded")
			}
			// After the first task ends, a waiting task starts.
			c.slots.Release()
			if c.second {
				c.slots.Release()
			}
			if err := c.slots.Acquire(context.Background()); err != nil {
				t.Fatal(err)
			}
			c.slots.Release()
		})
	}
}
