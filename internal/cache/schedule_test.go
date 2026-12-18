package cache

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/blackwell-systems/bibliomatics/internal/workspace"
)

// TestScheduleHelper is a stand-in render command. Modes:
//   - "fail": exit with status 1;
//   - "span:DIR": record start and end times in DIR, sleep briefly, copy;
//   - "sleep": block for up to a minute (to be cancelled);
//   - "child:FILE": start a child in the same process group that writes its
//     PID to FILE and sleeps, then block;
//   - "detach:FILE": start a child in a new session (setsid) that writes
//     its PID to FILE and sleeps, then exit at once, orphaning it;
//   - "doublefork:FILE": start an intermediate in a new session that starts
//     a sleeper (PID in FILE) and exits a second later; exit after 1.5 s.
func TestScheduleHelper(t *testing.T) {
	if os.Getenv("BIBLIOMATICS_SCHEDULE_HELPER") != "1" {
		return
	}
	args := os.Args[len(os.Args)-3:]
	mode, input, output := args[0], args[1], args[2]
	switch {
	case mode == "fail":
		os.Exit(1)
	case strings.HasPrefix(mode, "span:"):
		dir := strings.TrimPrefix(mode, "span:")
		name := filepath.Base(output)
		stamp := func(kind string) {
			_ = os.WriteFile(filepath.Join(dir, name+"."+kind), []byte(strconv.FormatInt(time.Now().UnixNano(), 10)), 0600)
		}
		stamp("start")
		time.Sleep(150 * time.Millisecond)
		stamp("end")
	case mode == "sleep":
		time.Sleep(time.Minute)
		os.Exit(5)
	case strings.HasPrefix(mode, "doublefork:"):
		// Start an intermediate in a new session that starts the sleeper and
		// exits a second later, orphaning it; then exit shortly after.
		if err := startIntermediate(strings.TrimPrefix(mode, "doublefork:")); err != nil {
			os.Exit(6)
		}
		time.Sleep(1500 * time.Millisecond)
		os.Exit(7)
	case strings.HasPrefix(mode, "intermediate:"):
		if err := startSleeper(strings.TrimPrefix(mode, "intermediate:"), false); err != nil {
			os.Exit(6)
		}
		time.Sleep(time.Second)
		os.Exit(0)
	case strings.HasPrefix(mode, "child:"), strings.HasPrefix(mode, "detach:"):
		file := mode[strings.IndexByte(mode, ':')+1:]
		if err := startSleeper(file, strings.HasPrefix(mode, "detach:")); err != nil {
			os.Exit(6)
		}
		if strings.HasPrefix(mode, "child:") {
			time.Sleep(time.Minute)
			os.Exit(5)
		}
		os.Exit(7) // Exit at once and leave the detached child behind.
	}
	b, err := os.ReadFile(input)
	if err != nil || os.WriteFile(output, append(b, '!'), 0600) != nil {
		os.Exit(2)
	}
	os.Exit(0)
}

func scheduleFixture(t *testing.T) (workspace.Root, func(mode, input string) []string) {
	t.Helper()
	t.Setenv("BIBLIOMATICS_SCHEDULE_HELPER", "1")
	root, err := workspace.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(string(root), "source"), []byte("source"), 0600); err != nil {
		t.Fatal(err)
	}
	return root, func(mode, input string) []string {
		return []string{os.Args[0], "-test.run=^TestScheduleHelper$", "--", mode, input, "{output}"}
	}
}

func spans(t *testing.T, dir string, names ...string) map[string][2]int64 {
	t.Helper()
	out := map[string][2]int64{}
	for _, n := range names {
		var v [2]int64
		for k, kind := range []string{"start", "end"} {
			b, err := os.ReadFile(filepath.Join(dir, n+"."+kind))
			if err != nil {
				t.Fatal(err)
			}
			v[k], _ = strconv.ParseInt(string(b), 10, 64)
		}
		out[n] = v
	}
	return out
}

func overlaps(a, b [2]int64) bool { return a[0] < b[1] && b[0] < a[1] }

func TestPlanGoldenKeyUnchanged(t *testing.T) {
	// Existing plans must keep byte-identical cache keys across scheduler changes.
	dir := t.TempDir()
	root, _ := workspace.Open(dir)
	if err := os.WriteFile(filepath.Join(dir, "source"), []byte("source"), 0600); err != nil {
		t.Fatal(err)
	}
	key, err := fingerprint(root, Request{Inputs: []string{"source"}, OptionalInputs: []string{"absent"}, Output: "build/out",
		Command: []string{"render", "source", "{output}"}, Identity: "renderer=v1"})
	if err != nil || key != "12995c7679f4697ce841196334b387cd7b1ecf7b6dba757a2c964068dd24b2a2" {
		t.Fatal(key, err)
	}
}

func TestPlanDependenciesInAnyOrderAndFailures(t *testing.T) {
	root, cmd := scheduleFixture(t)
	plan := BatchPlan{SchemaVersion: 1, Stages: []BatchStage{
		{ID: "late", DependsOn: []string{"middle"}, Output: "build/late", Command: cmd("copy", "build/middle"), Identity: "t"},
		{ID: "middle", DependsOn: []string{"first"}, Output: "build/middle", Command: cmd("copy", "build/first"), Identity: "t"},
		{ID: "first", Inputs: []string{"source"}, Output: "build/first", Command: cmd("copy", "source"), Identity: "t"},
	}}
	report, err := RunBatch(context.Background(), root, plan, 3, false, io.Discard)
	if err != nil {
		t.Fatal(err, report)
	}
	for _, s := range report.Stages {
		if s.Status != "rendered" {
			t.Fatal(report)
		}
	}
	// A failure blocks every transitive dependent; independent work still runs.
	plan.Stages[2].Command = cmd("fail", "source")
	plan.Stages = append(plan.Stages, BatchStage{ID: "other", Inputs: []string{"source"}, Output: "build/other",
		Command: cmd("copy", "source"), Identity: "t"})
	report, err = RunBatch(context.Background(), root, plan, 3, true, io.Discard)
	want := []string{"blocked", "blocked", "failed", "rendered"}
	for i, s := range report.Stages {
		if err == nil || s.Status != want[i] {
			t.Fatal(report, err)
		}
	}
	if !strings.Contains(report.Stages[0].Error, "middle") || !strings.Contains(report.Stages[1].Error, "first") {
		t.Fatal(report)
	}
}

func TestPlanRefusesBadGraphsAndClasses(t *testing.T) {
	root, cmd := scheduleFixture(t)
	base := func() BatchPlan {
		return BatchPlan{SchemaVersion: 1, Classes: map[string]BatchClass{"heavy": {Limit: 1}}, Stages: []BatchStage{
			{ID: "a", Class: "heavy", Inputs: []string{"source"}, Output: "build/a", Command: cmd("copy", "source"), Identity: "t"},
			{ID: "b", DependsOn: []string{"a"}, Output: "build/b", Command: cmd("copy", "build/a"), Identity: "t"},
		}}
	}
	for _, tt := range []struct {
		name, want string
		edit       func(*BatchPlan)
		limits     map[string]int
	}{
		{"cycle", "dependency cycle: a -> b -> a", func(p *BatchPlan) { p.Stages[0].DependsOn = []string{"b"} }, nil},
		{"unknown", "unknown dependency", func(p *BatchPlan) { p.Stages[1].DependsOn = []string{"z"} }, nil},
		{"self", "depends on itself", func(p *BatchPlan) { p.Stages[1].DependsOn = []string{"b"} }, nil},
		{"repeated", "repeated", func(p *BatchPlan) { p.Stages[1].DependsOn = []string{"a", "a"} }, nil},
		{"undeclared class", "undeclared class", func(p *BatchPlan) { p.Stages[1].Class = "light" }, nil},
		{"unused class", "no stage uses", func(p *BatchPlan) { p.Classes["light"] = BatchClass{Limit: 1} }, nil},
		{"zero limit", "limit must be", func(p *BatchPlan) { p.Classes["heavy"] = BatchClass{} }, nil},
		{"override unknown", "undeclared class", func(p *BatchPlan) {}, map[string]int{"light": 1}},
		{"override zero", "limit must be", func(p *BatchPlan) {}, map[string]int{"heavy": 0}},
		{"memory bounds", "memory:", func(p *BatchPlan) { p.Memory = &MemoryPolicy{PollMillis: 5} }, nil},
		{"port without range", "declare ports", func(p *BatchPlan) { p.Stages[0].Command = cmd("copy:{port}", "source") }, nil},
		{"range without port", "no command uses", func(p *BatchPlan) { p.Ports = &PortRange{First: 20000, Last: 20001} }, nil},
		{"range too small", "range has 1", func(p *BatchPlan) {
			p.Ports = &PortRange{First: 20000, Last: 20000}
			p.Stages[0].Command, p.Stages[1].Command = cmd("copy:{port}", "source"), cmd("copy:{port}", "build/a")
		}, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			plan := base()
			tt.edit(&plan)
			r, err := RunBatchWith(context.Background(), root, plan, BatchOptions{Workers: 2, ClassLimits: tt.limits})
			if err == nil || !strings.Contains(err.Error(), tt.want) || len(r.Stages) != 0 {
				t.Fatal(r, err)
			}
			if _, err := os.Stat(filepath.Join(string(root), "build")); !os.IsNotExist(err) {
				t.Fatal("plan executed before validation", err)
			}
		})
	}
}

func TestPlanClassLimits(t *testing.T) {
	root, cmd := scheduleFixture(t)
	dir := filepath.Join(string(root), "spans")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	stage := func(id, class string) BatchStage {
		return BatchStage{ID: id, Class: class, Inputs: []string{"source"}, Output: "build/" + id,
			Command: cmd("span:"+dir, "source"), Identity: "t"}
	}
	plan := BatchPlan{SchemaVersion: 1, Classes: map[string]BatchClass{"heavy": {Limit: 1}, "light": {Limit: 2}},
		Stages: []BatchStage{stage("h1", "heavy"), stage("h2", "heavy"), stage("l1", "light"), stage("l2", "light")}}
	report, err := RunBatch(context.Background(), root, plan, 4, false, io.Discard)
	if err != nil {
		t.Fatal(err, report)
	}
	s := spans(t, dir, "h1", "h2", "l1", "l2")
	if overlaps(s["h1"], s["h2"]) {
		t.Fatal("two heavy stages overlapped", s)
	}
	// Light work runs alongside a heavy stage.
	if !overlaps(s["h1"], s["l1"]) && !overlaps(s["h1"], s["l2"]) {
		t.Fatal("light stages did not run alongside the heavy stage", s)
	}
	// The CLI override serializes the light class too, and the total cap still applies.
	for _, n := range []string{"h1", "h2", "l1", "l2"} {
		for _, kind := range []string{"start", "end"} {
			_ = os.Remove(filepath.Join(dir, n+"."+kind))
		}
	}
	if _, err := RunBatchWith(context.Background(), root, plan, BatchOptions{Workers: 1, Force: true}); err != nil {
		t.Fatal(err)
	}
	s = spans(t, dir, "h1", "h2", "l1", "l2")
	for _, a := range []string{"h1", "h2", "l1"} {
		for _, b := range []string{"h2", "l1", "l2"} {
			if a != b && overlaps(s[a], s[b]) {
				t.Fatal("one worker ran two stages at once", a, b, s)
			}
		}
	}
	if _, err := RunBatchWith(context.Background(), root, plan, BatchOptions{Workers: 4, Force: true,
		ClassLimits: map[string]int{"light": 1}}); err != nil {
		t.Fatal(err)
	}
	s = spans(t, dir, "l1", "l2")
	if overlaps(s["l1"], s["l2"]) {
		t.Fatal("class limit override ignored", s)
	}
}

// fakeClock advances by step on every reading.
type fakeClock struct {
	mu   sync.Mutex
	now  time.Time
	step time.Duration
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(c.step)
	return c.now
}

func TestPlanMemoryAdmission(t *testing.T) {
	root, cmd := scheduleFixture(t)
	plan := BatchPlan{SchemaVersion: 1, Classes: map[string]BatchClass{"heavy": {Limit: 1, MemorySensitive: true}},
		Memory: &MemoryPolicy{PollMillis: 10, AdmissionTimeoutSeconds: 60},
		Stages: []BatchStage{
			{ID: "heavy", Class: "heavy", Inputs: []string{"source"}, Output: "build/heavy", Command: cmd("copy", "source"), Identity: "t"},
			{ID: "plain", Inputs: []string{"source"}, Output: "build/plain", Command: cmd("copy", "source"), Identity: "t"},
		}}
	var calls atomic.Int32
	pressure := FuncPressure(func() (PressureLevel, error) {
		if calls.Add(1) <= 3 {
			return PressureWarning, nil
		}
		return PressureNormal, nil
	})
	clock := &fakeClock{now: time.Unix(0, 0), step: time.Second}
	var logs lockedBuffer
	report, err := RunBatchWith(context.Background(), root, plan, BatchOptions{Workers: 2, Pressure: pressure, Now: clock.Now, Logs: &logs})
	if err != nil {
		t.Fatal(err, report)
	}
	if report.Stages[0].AdmissionWaitMillis < 2000 || report.Stages[1].AdmissionWaitMillis != 0 {
		t.Fatal("admission wait not recorded for the sensitive class only", report)
	}
	// The wait is logged when it starts and when it ends.
	if text := logs.String(); !strings.Contains(text, "memory admission: 1 stage(s) waiting at warning pressure (admits at normal), 0s elapsed, gives up at 1m0s") ||
		!strings.Contains(text, "memory admission: heavy admitted at normal pressure after") {
		t.Fatal(text)
	}
	// Pressure that never clears fails the stage after the bounded wait.
	plan.Memory.AdmissionTimeoutSeconds = 5
	report, err = RunBatchWith(context.Background(), root, plan, BatchOptions{Workers: 2, Force: true, Now: clock.Now,
		Pressure: FuncPressure(func() (PressureLevel, error) { return PressureCritical, nil })})
	if err == nil || report.Stages[0].Status != "failed" || !strings.Contains(report.Stages[0].Error, "admission timed out") ||
		report.Stages[1].Status != "rendered" {
		t.Fatal(report, err)
	}
	// A long wait is logged periodically, then its end.
	AdmissionLogEvery = 2 * time.Second
	t.Cleanup(func() { AdmissionLogEvery = 30 * time.Second })
	logs.Reset()
	_, err = RunBatchWith(context.Background(), root, plan, BatchOptions{Workers: 2, Force: true, Now: clock.Now, Logs: &logs,
		Pressure: FuncPressure(func() (PressureLevel, error) { return PressureCritical, nil })})
	if text := logs.String(); err == nil || strings.Count(text, "stage(s) waiting at critical pressure") < 2 ||
		!strings.Contains(text, "memory admission: heavy gave up after 5s at critical pressure (admits at normal)") {
		t.Fatal(err, text)
	}
	// admit_at warning starts at warning pressure, but still waits at critical.
	plan.Memory.AdmitAt = "warning"
	report, err = RunBatchWith(context.Background(), root, plan, BatchOptions{Workers: 2, Force: true, Now: clock.Now,
		Pressure: FuncPressure(func() (PressureLevel, error) { return PressureWarning, nil })})
	if err != nil || report.Stages[0].AdmissionWaitMillis != 0 {
		t.Fatal(report, err)
	}
	report, err = RunBatchWith(context.Background(), root, plan, BatchOptions{Workers: 2, Force: true, Now: clock.Now,
		Pressure: FuncPressure(func() (PressureLevel, error) { return PressureCritical, nil })})
	if err == nil || !strings.Contains(report.Stages[0].Error, "admission timed out") {
		t.Fatal(report, err)
	}
	plan.Memory.AdmitAt = "critical"
	if _, err := RunBatchWith(context.Background(), root, plan, BatchOptions{Workers: 2}); err == nil || !strings.Contains(err.Error(), "admit_at") {
		t.Fatal("accepted admit_at critical", err)
	}
	plan.Memory.AdmitAt = ""
	// An unavailable signal is never treated as normal.
	report, err = RunBatchWith(context.Background(), root, plan, BatchOptions{Workers: 2, Force: true,
		Pressure: FuncPressure(func() (PressureLevel, error) { return PressureCritical, ErrPressureUnavailable })})
	if err == nil || report.Stages[0].Status != "failed" || !strings.Contains(report.Stages[0].Error, "unavailable") {
		t.Fatal(report, err)
	}
}

func TestPlanAbortsUnderSustainedPressure(t *testing.T) {
	root, cmd := scheduleFixture(t)
	stopGrace = 2 * time.Second
	t.Cleanup(func() { stopGrace = 10 * time.Second })
	plan := BatchPlan{SchemaVersion: 1, Classes: map[string]BatchClass{"heavy": {Limit: 1, MemorySensitive: true}},
		Memory: &MemoryPolicy{PollMillis: 10, AbortAfterSeconds: 3},
		Stages: []BatchStage{
			{ID: "heavy", Class: "heavy", Inputs: []string{"source"}, Output: "build/heavy", Command: cmd("sleep", "source"), Identity: "t"},
			{ID: "after", DependsOn: []string{"heavy"}, Output: "build/after", Command: cmd("copy", "build/heavy"), Identity: "t"},
		}}
	var running atomic.Bool
	pressure := FuncPressure(func() (PressureLevel, error) {
		if running.Load() {
			return PressureCritical, nil
		}
		running.Store(true) // Admit the first sample, then report critical pressure.
		return PressureNormal, nil
	})
	clock := &fakeClock{now: time.Unix(0, 0), step: time.Second}
	begin := time.Now()
	report, err := RunBatchWith(context.Background(), root, plan, BatchOptions{Workers: 2, Pressure: pressure, Now: clock.Now})
	if err == nil || report.Stages[0].Status != "aborted" || report.Stages[1].Status != "blocked" {
		t.Fatal(report, err)
	}
	if time.Since(begin) > 30*time.Second || report.Stages[0].ProcessGroup == 0 {
		t.Fatal("abort did not stop the stage promptly", report)
	}
	if _, err := os.Stat(filepath.Join(string(root), "build/heavy")); !os.IsNotExist(err) {
		t.Fatal("aborted stage published output", err)
	}
}

func TestPlanStablePorts(t *testing.T) {
	root, cmd := scheduleFixture(t)
	plan := BatchPlan{SchemaVersion: 1, Ports: &PortRange{First: 20000, Last: 20003}, Stages: []BatchStage{
		{ID: "a", Inputs: []string{"source"}, Output: "build/a", Command: cmd("copy", "source"), Identity: "t"},
		{ID: "b", Inputs: []string{"source"}, Output: "build/b", Command: cmd("copy", "source"), Identity: "t"},
		{ID: "c", Inputs: []string{"source"}, Output: "build/c", Command: cmd("copy", "source"), Identity: "t"},
	}}
	for i := range plan.Stages {
		c := plan.Stages[i].Command // [exe, -test.run, --, mode, input, {output}]
		plan.Stages[i].Command = append(append(append([]string{}, c[:3]...), "port={port}"), c[3:]...)
	}
	first, err := allocatePorts(plan)
	if err != nil || len(first) != 3 {
		t.Fatal(first, err)
	}
	seen := map[int]bool{}
	for _, p := range first {
		if p < 20000 || p > 20003 || seen[p] {
			t.Fatal(first)
		}
		seen[p] = true
	}
	// Reordering stages does not move any output's port.
	reordered := plan
	reordered.Stages = []BatchStage{plan.Stages[2], plan.Stages[0], plan.Stages[1]}
	again, _ := allocatePorts(reordered)
	if again[0] != first[2] || again[1] != first[0] || again[2] != first[1] {
		t.Fatal(first, again)
	}
	t.Setenv("BIBLIOMATICS_SCHEDULE_HELPER", "1")
	report, err := RunBatch(context.Background(), root, plan, 2, false, io.Discard)
	if err != nil {
		t.Fatal(err, report)
	}
	for i, s := range report.Stages {
		if s.Port != first[i] {
			t.Fatal(report, first)
		}
	}
	// The resolved port is part of the cache key: a different range renders again.
	plan.Ports = &PortRange{First: 30000, Last: 30003}
	report, err = RunBatch(context.Background(), root, plan, 2, false, io.Discard)
	if err != nil || report.Stages[0].Status != "rendered" {
		t.Fatal(report, err)
	}
}

func alive(pid int) bool { return processAlive(pid) }

func TestPlanCancellationStopsTheProcessGroup(t *testing.T) {
	if !groupsSupported {
		t.Skip("process groups are unavailable")
	}
	stopGrace = 2 * time.Second
	t.Cleanup(func() { stopGrace = 10 * time.Second })
	root, cmd := scheduleFixture(t)
	pidFile := filepath.Join(string(root), "child.pid")
	plan := BatchPlan{SchemaVersion: 1, Stages: []BatchStage{
		{ID: "a", Inputs: []string{"source"}, Output: "build/a", Command: cmd("child:"+pidFile, "source"), Identity: "t"},
	}}
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		for i := 0; i < 400; i++ {
			if _, err := os.Stat(pidFile); err == nil {
				break
			}
			time.Sleep(25 * time.Millisecond)
		}
		cancel()
	}()
	report, err := RunBatch(ctx, root, plan, 1, false, io.Discard)
	if err == nil || report.Stages[0].Status != "failed" || report.Stages[0].ProcessGroup == 0 {
		t.Fatal(report, err)
	}
	b, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatal(err)
	}
	pid, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	deadline := time.Now().Add(5 * time.Second)
	for alive(pid) && time.Now().Before(deadline) {
		time.Sleep(25 * time.Millisecond)
	}
	if alive(pid) {
		t.Fatal("a child in the stage's process group survived cancellation")
	}
}

func TestPlanDetachedChildOwnership(t *testing.T) {
	if !groupsSupported {
		t.Skip("process groups are unavailable")
	}
	stopGrace = 2 * time.Second
	t.Cleanup(func() { stopGrace = 10 * time.Second })
	root, cmd := scheduleFixture(t)
	pidFile := filepath.Join(string(root), "detached.pid")
	plan := BatchPlan{SchemaVersion: 1, Stages: []BatchStage{
		{ID: "a", Inputs: []string{"source"}, Output: "build/a", Command: cmd("detach:"+pidFile, "source"), Identity: "t"},
	}}
	report, _ := RunBatch(context.Background(), root, plan, 1, false, io.Discard)
	b, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatal(err, report)
	}
	pid, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	t.Cleanup(func() { killProcess(pid) })
	if report.ProcessOwnership == "group+subreaper" {
		// The detached child was reparented here and stopped by ancestry.
		deadline := time.Now().Add(5 * time.Second)
		for alive(pid) && time.Now().Before(deadline) {
			time.Sleep(25 * time.Millisecond)
		}
		if alive(pid) || report.Stages[0].OrphansStopped < 1 {
			t.Fatal("detached child survived with a subreaper", report)
		}
		return
	}
	// Without a subreaper, a child that called setsid is stopped only if a
	// sample recorded it before its parent exited (it did not live through
	// one sampling interval here, so it may escape); this is the documented limit.
	if report.ProcessOwnership != "group" {
		t.Fatal(report)
	}
	if report.Stages[0].DescendantsStopped > 0 {
		deadline := time.Now().Add(5 * time.Second)
		for alive(pid) && time.Now().Before(deadline) {
			time.Sleep(25 * time.Millisecond)
		}
		if alive(pid) {
			t.Fatal("a recorded detached child survived", report)
		}
	}
}

func TestPlanStopsADoubleForkedSetsidDescendant(t *testing.T) {
	if !groupsSupported {
		t.Skip("process groups are unavailable")
	}
	stopGrace, sampleInterval = 2*time.Second, 100*time.Millisecond
	t.Cleanup(func() { stopGrace, sampleInterval = 10*time.Second, time.Second })
	root, cmd := scheduleFixture(t)
	pidFile := filepath.Join(string(root), "grandchild.pid")
	plan := BatchPlan{SchemaVersion: 1, Stages: []BatchStage{
		{ID: "a", Inputs: []string{"source"}, Output: "build/a", Command: cmd("doublefork:"+pidFile, "source"), Identity: "t"},
	}}
	report, _ := RunBatch(context.Background(), root, plan, 1, false, io.Discard)
	b, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatal(err, report)
	}
	pid, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	t.Cleanup(func() { killProcess(pid) })
	deadline := time.Now().Add(5 * time.Second)
	for alive(pid) && time.Now().Before(deadline) {
		time.Sleep(25 * time.Millisecond)
	}
	s := report.Stages[0]
	if alive(pid) || len(s.Survivors) != 0 {
		t.Fatal("a double-forked setsid descendant survived the stage", report)
	}
	// Recorded while it ran, then stopped by PID and start time (or, on Linux, as an orphan).
	if s.DescendantsRecorded < 2 || s.DescendantsStopped+s.OrphansStopped < 1 {
		t.Fatal(report)
	}
}

func TestPlanAbortLevel(t *testing.T) {
	root, cmd := scheduleFixture(t)
	stopGrace = 2 * time.Second
	t.Cleanup(func() { stopGrace = 10 * time.Second })
	plan := func(level, mode string) BatchPlan {
		return BatchPlan{SchemaVersion: 1, Classes: map[string]BatchClass{"heavy": {Limit: 1, MemorySensitive: true}},
			Memory: &MemoryPolicy{PollMillis: 10, AbortAfterSeconds: 3, AbortLevel: level},
			Stages: []BatchStage{{ID: "heavy", Class: "heavy", Inputs: []string{"source"}, Output: "build/heavy",
				Command: cmd(mode, "source"), Identity: "t"}}}
	}
	warningAfterAdmission := func() PressureSource {
		var admitted atomic.Bool
		return FuncPressure(func() (PressureLevel, error) {
			if admitted.Swap(true) {
				return PressureWarning, nil
			}
			return PressureNormal, nil
		})
	}
	clock := &fakeClock{now: time.Unix(0, 0), step: time.Second}
	// Sustained warning aborts when the level is warning.
	report, err := RunBatchWith(context.Background(), root, plan("warning", "sleep"),
		BatchOptions{Workers: 1, Pressure: warningAfterAdmission(), Now: clock.Now})
	if err == nil || report.Stages[0].Status != "aborted" {
		t.Fatal(report, err)
	}
	// The default critical level ignores warning pressure.
	report, err = RunBatchWith(context.Background(), root, plan("", "copy"),
		BatchOptions{Workers: 1, Pressure: warningAfterAdmission(), Now: clock.Now})
	if err != nil || report.Stages[0].Status != "rendered" {
		t.Fatal(report, err)
	}
	if _, err := RunBatch(context.Background(), root, plan("severe", "copy"), 1, true, io.Discard); err == nil ||
		!strings.Contains(err.Error(), "abort_level") {
		t.Fatal(err)
	}
}

func TestPlanInProcessProducer(t *testing.T) {
	root, _ := scheduleFixture(t)
	calls := 0
	produce := func(ctx context.Context, output string) error {
		calls++
		return os.WriteFile(output, []byte("unit"), 0600)
	}
	plan := BatchPlan{SchemaVersion: 1, Classes: map[string]BatchClass{"tabs": {Limit: 1}}, Stages: []BatchStage{
		{ID: "unit", Class: "tabs", Inputs: []string{"source"}, Output: "build/unit.pdf", Identity: "driver=d0",
			Command: []string{"bibliomatics-driver", "unit", "{output}"}, Produce: produce},
	}}
	for i, want := range []string{"rendered", "cache-hit"} {
		report, err := RunBatch(context.Background(), root, plan, 1, false, io.Discard)
		if err != nil || report.Stages[0].Status != want || calls != 1 {
			t.Fatal(i, report, err, calls)
		}
	}
	plan.Stages[0].Produce = func(context.Context, string) error { return errors.New("layout failed") }
	report, err := RunBatch(context.Background(), root, plan, 1, true, io.Discard)
	if err == nil || report.Stages[0].Status != "failed" || !strings.Contains(report.Stages[0].Error, "layout failed") {
		t.Fatal(report, err)
	}
	if b, _ := os.ReadFile(filepath.Join(string(root), "build/unit.pdf")); string(b) != "unit" {
		t.Fatal("a failed producer replaced the published output")
	}
}

// lockedBuffer is a bytes.Buffer safe for concurrent writes and reads.
type lockedBuffer struct {
	mu sync.Mutex
	b  strings.Builder
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

func (l *lockedBuffer) Reset() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.b.Reset()
}
