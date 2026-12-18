package cache

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/blackwell-systems/bibliomatics/internal/workspace"
)

// BatchPlan is a trusted, local build description. It is not an evidence
// plan, a sandbox, or a publication approval. Stages may appear in any order;
// dependencies must form an acyclic graph.
type BatchPlan struct {
	SchemaVersion int                   `json:"schema_version"`
	Classes       map[string]BatchClass `json:"classes,omitempty"`
	Memory        *MemoryPolicy         `json:"memory,omitempty"`
	Ports         *PortRange            `json:"ports,omitempty"`
	Stages        []BatchStage          `json:"stages"`
}

// BatchClass limits how many stages of one resource class run at once.
// Memory-sensitive classes start only under normal host memory pressure.
type BatchClass struct {
	Limit           int  `json:"limit"`
	MemorySensitive bool `json:"memory_sensitive,omitempty"`
}

// MemoryPolicy bounds memory-aware admission. Zero values take the defaults.
type MemoryPolicy struct {
	// AdmissionTimeoutSeconds bounds how long a memory-sensitive stage waits
	// for normal pressure before it fails (default 1800, at most 86400).
	AdmissionTimeoutSeconds int `json:"admission_timeout_seconds,omitempty"`
	// AbortAfterSeconds, when positive, aborts running memory-sensitive stages
	// after pressure at or above AbortLevel lasts that long (at most 86400).
	AbortAfterSeconds int `json:"abort_after_seconds,omitempty"`
	// AbortLevel is "warning" or "critical" (default critical).
	AbortLevel string `json:"abort_level,omitempty"`
	// PollMillis is the pressure sampling interval (default 1000, 10 to 60000).
	PollMillis int `json:"poll_ms,omitempty"`
	// AdmitAt is the highest pressure at which a memory-sensitive stage
	// starts: "normal" (the default) or "warning" (critical pressure still
	// waits). macOS commonly reports warning pressure under ordinary desktop
	// load, with swap to spare.
	AdmitAt string `json:"admit_at,omitempty"`
}

// ParseAdmitAt parses an admission threshold ("" is normal).
func ParseAdmitAt(s string) (PressureLevel, error) {
	switch s {
	case "", "normal":
		return PressureNormal, nil
	case "warning":
		return PressureWarning, nil
	}
	return 0, fmt.Errorf("memory: admit_at must be normal or warning")
}

// AdmissionLogEvery is how often a wait for memory admission is logged.
var AdmissionLogEvery = 30 * time.Second

// PortRange is the inclusive range a {port} placeholder is allocated from.
type PortRange struct {
	First int `json:"first"`
	Last  int `json:"last"`
}

type BatchStage struct {
	ID             string   `json:"id"`
	DependsOn      []string `json:"depends_on,omitempty"`
	Class          string   `json:"class,omitempty"`
	Inputs         []string `json:"inputs"`
	OptionalInputs []string `json:"optional_inputs,omitempty"`
	Output         string   `json:"output"`
	Command        []string `json:"command"`
	Identity       string   `json:"identity"`
	TimeoutSeconds int      `json:"timeout_seconds,omitempty"`
	// Produce, set only by Go callers, writes the output in-process (see
	// Request.Produce); Command then only describes the producer.
	Produce func(ctx context.Context, output string) error `json:"-"`
}

type StageResult struct {
	ID            string `json:"id"`
	Status        string `json:"status"`
	ElapsedMillis int64  `json:"elapsed_ms"`
	Error         string `json:"error,omitempty"`
	Class         string `json:"class,omitempty"`
	Port          int    `json:"port,omitempty"`
	// AdmissionWaitMillis is how long the stage waited for normal memory pressure.
	AdmissionWaitMillis int64 `json:"admission_wait_ms,omitempty"`
	// ProcessGroup is the process group the stage's command led.
	ProcessGroup int `json:"process_group,omitempty"`
	// GroupStopped reports group members still running after the command exited.
	GroupStopped bool `json:"group_stopped,omitempty"`
	// OrphansStopped counts orphaned descendants stopped when the stage ended.
	OrphansStopped int `json:"orphans_stopped,omitempty"`
	// DescendantsRecorded counts descendants sampled while the stage ran.
	DescendantsRecorded int `json:"descendants_recorded,omitempty"`
	// DescendantsStopped counts recorded descendants still alive at the end, then stopped.
	DescendantsStopped int `json:"descendants_stopped,omitempty"`
	// Survivors lists recorded descendants still alive after SIGKILL.
	Survivors []int `json:"survivors,omitempty"`
}

type BatchResult struct {
	SchemaVersion int           `json:"schema_version"`
	ElapsedMillis int64         `json:"elapsed_ms"`
	Stages        []StageResult `json:"stages"`
	// ProcessOwnership names what cancellation can reach on this host:
	// "group+subreaper" (Linux), "group" (macOS) or "command".
	ProcessOwnership string `json:"process_ownership,omitempty"`
}

// BatchOptions configures RunBatchWith. Zero values take the defaults.
type BatchOptions struct {
	Workers int
	Force   bool
	// ClassLimits overrides the plan's class limits by class name.
	ClassLimits map[string]int
	// Pressure is the memory pressure source (default HostPressure).
	Pressure PressureSource
	// Now is the clock for admission waits and abort timing (default time.Now).
	Now  func() time.Time
	Logs io.Writer
}

type preparedStage struct {
	request   Request
	deps      []int
	timeout   time.Duration
	class     string
	port      int
	sensitive bool
}

type preparedBatch struct {
	stages []preparedStage
	limits map[string]int
	memory MemoryPolicy
}

func containsPath(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func overlap(a, b string) bool {
	return containsPath(a, b) || containsPath(b, a)
}

// findCycle returns the IDs on one dependency cycle, or nil.
func findCycle(plan BatchPlan, deps [][]int) []string {
	const (
		unseen = iota
		active
		done
	)
	state := make([]int, len(deps))
	var stack []int
	var cycle []string
	var visit func(int) bool
	visit = func(i int) bool {
		state[i] = active
		stack = append(stack, i)
		for _, j := range deps[i] {
			if state[j] == active {
				for k := len(stack) - 1; k >= 0; k-- {
					cycle = append([]string{plan.Stages[stack[k]].ID}, cycle...)
					if stack[k] == j {
						break
					}
				}
				return true
			}
			if state[j] == unseen && visit(j) {
				return true
			}
		}
		stack = stack[:len(stack)-1]
		state[i] = done
		return false
	}
	for i := range deps {
		if state[i] == unseen && visit(i) {
			return cycle
		}
	}
	return nil
}

// allocatePorts gives each output whose command uses {port} a port from the
// range: the output path's FNV-1a hash modulo the range size, probing upward
// in sorted output order on collision. It depends only on the plan.
func allocatePorts(plan BatchPlan) (map[int]int, error) {
	var users []int
	for i, s := range plan.Stages {
		for _, arg := range s.Command {
			if strings.Contains(arg, "{port}") {
				users = append(users, i)
				break
			}
		}
	}
	if len(users) == 0 {
		if plan.Ports != nil {
			return nil, fmt.Errorf("ports declared but no command uses {port}")
		}
		return nil, nil
	}
	r := plan.Ports
	if r == nil || r.First < 1024 || r.Last > 65535 || r.First > r.Last {
		return nil, fmt.Errorf("commands use {port}: declare ports {first, last} within 1024–65535")
	}
	size := r.Last - r.First + 1
	if len(users) > size {
		return nil, fmt.Errorf("%d stages use {port} but the range has %d ports", len(users), size)
	}
	sort.Slice(users, func(a, b int) bool { return plan.Stages[users[a]].Output < plan.Stages[users[b]].Output })
	taken, out := map[int]bool{}, map[int]int{}
	for _, i := range users {
		h := fnv.New32a()
		_, _ = h.Write([]byte(filepath.ToSlash(filepath.Clean(plan.Stages[i].Output))))
		slot := int(h.Sum32() % uint32(size))
		for taken[slot] {
			slot = (slot + 1) % size
		}
		taken[slot] = true
		out[i] = r.First + slot
	}
	return out, nil
}

// Validate the entire plan before starting any command. Generated inputs must
// name the exact output of an explicit dependency. Broad input directories
// containing another stage's output are deliberately unsupported.
func prepareBatch(root workspace.Root, plan BatchPlan, opts BatchOptions) (preparedBatch, error) {
	var none preparedBatch
	if plan.SchemaVersion != 1 || len(plan.Stages) == 0 || len(plan.Stages) > 4096 {
		return none, fmt.Errorf("batch requires schema version 1 and 1–4096 stages")
	}
	ids := make(map[string]int)
	outputs := make([]string, len(plan.Stages))
	metas := make([]string, len(plan.Stages))
	for i, s := range plan.Stages {
		if s.ID == "" || strings.TrimSpace(s.ID) != s.ID {
			return none, fmt.Errorf("invalid stage ID at %d", i)
		}
		if _, ok := ids[s.ID]; ok {
			return none, fmt.Errorf("duplicate stage ID %q", s.ID)
		}
		ids[s.ID] = i
		var err error
		outputs[i], err = root.Resolve("", s.Output)
		if err != nil {
			return none, fmt.Errorf("stage %s: %w", s.ID, err)
		}
		if outputs[i] == string(root) {
			return none, fmt.Errorf("stage %s: output is workspace root", s.ID)
		}
		metas[i], err = root.Resolve("", s.Output+".cache.json")
		if err != nil {
			return none, err
		}
		for j := 0; j < i; j++ {
			for _, a := range []string{outputs[i], metas[i]} {
				for _, b := range []string{outputs[j], metas[j]} {
					if overlap(a, b) {
						return none, fmt.Errorf("overlapping outputs for %s and %s", s.ID, plan.Stages[j].ID)
					}
				}
			}
		}
		if overlap(outputs[i], metas[i]) {
			return none, fmt.Errorf("stage %s: output overlaps cache metadata", s.ID)
		}
	}
	// Dependencies may name any stage; refuse unknown, self, repeated and cyclic ones.
	deps := make([][]int, len(plan.Stages))
	depSets := make([]map[int]bool, len(plan.Stages))
	for i, s := range plan.Stages {
		depSets[i] = map[int]bool{}
		for _, id := range s.DependsOn {
			j, ok := ids[id]
			switch {
			case !ok:
				return none, fmt.Errorf("stage %s: unknown dependency %q", s.ID, id)
			case j == i:
				return none, fmt.Errorf("stage %s: depends on itself", s.ID)
			case depSets[i][j]:
				return none, fmt.Errorf("stage %s: dependency %q repeated", s.ID, id)
			}
			depSets[i][j] = true
			deps[i] = append(deps[i], j)
		}
	}
	if cycle := findCycle(plan, deps); cycle != nil {
		return none, fmt.Errorf("dependency cycle: %s", strings.Join(append(cycle, cycle[0]), " -> "))
	}
	// Resource classes: every stage class declared, every declared class used.
	limits, used := map[string]int{}, map[string]bool{}
	for name, c := range plan.Classes {
		if name == "" || strings.TrimSpace(name) != name {
			return none, fmt.Errorf("invalid class name %q", name)
		}
		if c.Limit < 1 || c.Limit > 16 {
			return none, fmt.Errorf("class %s: limit must be between 1 and 16", name)
		}
		limits[name] = c.Limit
	}
	for name, limit := range opts.ClassLimits {
		if _, ok := plan.Classes[name]; !ok {
			return none, fmt.Errorf("class limit for undeclared class %q", name)
		}
		if limit < 1 || limit > 16 {
			return none, fmt.Errorf("class %s: limit must be between 1 and 16", name)
		}
		limits[name] = limit
	}
	for _, s := range plan.Stages {
		if s.Class == "" {
			continue
		}
		if _, ok := plan.Classes[s.Class]; !ok {
			return none, fmt.Errorf("stage %s: undeclared class %q", s.ID, s.Class)
		}
		used[s.Class] = true
	}
	for name := range plan.Classes {
		if !used[name] {
			return none, fmt.Errorf("class %s is declared but no stage uses it", name)
		}
	}
	memory := MemoryPolicy{AdmissionTimeoutSeconds: 1800, PollMillis: 1000, AbortLevel: "critical", AdmitAt: "normal"}
	if m := plan.Memory; m != nil {
		if m.AdmissionTimeoutSeconds < 0 || m.AdmissionTimeoutSeconds > 86400 || m.AbortAfterSeconds < 0 ||
			m.AbortAfterSeconds > 86400 || (m.PollMillis != 0 && (m.PollMillis < 10 || m.PollMillis > 60000)) {
			return none, fmt.Errorf("memory: admission_timeout_seconds and abort_after_seconds must be 0–86400 and poll_ms 10–60000")
		}
		if m.AdmissionTimeoutSeconds > 0 {
			memory.AdmissionTimeoutSeconds = m.AdmissionTimeoutSeconds
		}
		if m.PollMillis > 0 {
			memory.PollMillis = m.PollMillis
		}
		memory.AbortAfterSeconds = m.AbortAfterSeconds
		switch m.AbortLevel {
		case "", "critical":
			memory.AbortLevel = "critical"
		case "warning":
			memory.AbortLevel = "warning"
		default:
			return none, fmt.Errorf("memory: abort_level must be warning or critical")
		}
		if _, err := ParseAdmitAt(m.AdmitAt); err != nil {
			return none, err
		}
		if m.AdmitAt != "" {
			memory.AdmitAt = m.AdmitAt
		}
	}
	ports, err := allocatePorts(plan)
	if err != nil {
		return none, err
	}
	prepared := make([]preparedStage, len(plan.Stages))
	for i, s := range plan.Stages {
		p := &prepared[i]
		if s.TimeoutSeconds < 0 || s.TimeoutSeconds > 86400 {
			return none, fmt.Errorf("stage %s: timeout_seconds must be between 0 and 86400", s.ID)
		}
		p.timeout = time.Duration(s.TimeoutSeconds) * time.Second
		p.class, p.port, p.deps = s.Class, ports[i], deps[i]
		p.sensitive = s.Class != "" && plan.Classes[s.Class].MemorySensitive
		command := append([]string(nil), s.Command...)
		if p.port != 0 {
			// The resolved port is part of the command, so of the cache key.
			for k := range command {
				command[k] = strings.ReplaceAll(command[k], "{port}", strconv.Itoa(p.port))
			}
		}
		p.request = Request{Inputs: append([]string(nil), s.Inputs...), OptionalInputs: append([]string(nil), s.OptionalInputs...), Output: s.Output, Command: command, Identity: s.Identity, Force: opts.Force, Produce: s.Produce}
		for _, j := range deps[i] {
			p.request.Inputs = append(p.request.Inputs, plan.Stages[j].Output)
		}
		if err := checkLockPaths(root, p.request); err != nil {
			return none, fmt.Errorf("stage %s: %w", s.ID, err)
		}
		count := 0
		for _, arg := range s.Command {
			count += strings.Count(arg, "{output}")
		}
		if len(p.request.Inputs) == 0 || s.Identity == "" || len(s.Command) == 0 || s.Command[0] == "" || count != 1 {
			return none, fmt.Errorf("stage %s: inputs, identity, command and exactly one output placeholder required", s.ID)
		}
		for group, inputs := range [][]string{p.request.Inputs, p.request.OptionalInputs} {
			for _, name := range inputs {
				path, err := root.Resolve("", name)
				if err != nil {
					return none, fmt.Errorf("stage %s: %w", s.ID, err)
				}
				for j := range outputs {
					if overlap(path, metas[j]) || (overlap(path, outputs[j]) && !(group == 0 && depSets[i][j] && path == outputs[j])) {
						return none, fmt.Errorf("stage %s: input %q overlaps output or metadata of %s without an exact required dependency", s.ID, name, plan.Stages[j].ID)
					}
				}
			}
		}
	}
	return preparedBatch{stages: prepared, limits: limits, memory: memory}, nil
}

type lockedWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (w *lockedWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.w.Write(p)
}

// RunBatch runs a plan with a worker limit and the default options.
func RunBatch(ctx context.Context, root workspace.Root, plan BatchPlan, workers int, force bool, logs io.Writer) (BatchResult, error) {
	return RunBatchWith(ctx, root, plan, BatchOptions{Workers: workers, Force: force, Logs: logs})
}

// errAborted cancels a memory-sensitive stage under sustained memory pressure.
var errAborted = errors.New("aborted after sustained memory pressure")

// RunBatchWith executes dependency-ready stages through a bounded worker
// pool. A stage starts as soon as a worker is free, every dependency has
// rendered or hit the cache, its class is below its limit and, for a
// memory-sensitive class, host memory pressure is normal; ready stages start
// in plan order, so one slow stage does not hold back other ready work. A
// failed, aborted or blocked stage blocks its dependents, but independent
// work remains eligible. Reports retain plan order. Each artifact is still
// published by Render and its cache checks. A batch holds exclusive
// workspace ownership. Commands must isolate all undeclared scratch state
// themselves and must not invoke render-cache recursively.
func RunBatchWith(ctx context.Context, root workspace.Root, plan BatchPlan, opts BatchOptions) (BatchResult, error) {
	result := BatchResult{SchemaVersion: 1}
	if opts.Workers < 1 || opts.Workers > 16 {
		return result, fmt.Errorf("workers must be between 1 and 16")
	}
	if opts.Pressure == nil {
		opts.Pressure = HostPressure{}
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.Logs == nil {
		opts.Logs = io.Discard
	}
	batch, err := prepareBatch(root, plan, opts)
	if err != nil {
		return result, err
	}
	unlock, err := lockWorkspace(root, true)
	if err != nil {
		return result, err
	}
	defer unlock()
	subreaperOnce.Do(func() { subreaperActive = enableSubreaper() })
	result.ProcessOwnership = processOwnership()
	prepared := batch.stages
	start := opts.Now()
	result.Stages = make([]StageResult, len(prepared))
	for i, s := range plan.Stages {
		result.Stages[i] = StageResult{ID: s.ID, Status: "pending", Class: s.Class, Port: prepared[i].port}
	}
	writer := &lockedWriter{w: opts.Logs}
	type completion struct {
		index   int
		changed bool
		err     error
		elapsed time.Duration
		process processRecord
	}
	done := make(chan completion)
	running, byClass := 0, map[string]int{}
	cancels := make([]context.CancelFunc, len(prepared))
	waitingSince := make([]time.Time, len(prepared))
	aborted := make([]bool, len(prepared))
	var criticalSince time.Time // When pressure first reached the abort level.
	admitAt, _ := ParseAdmitAt(batch.memory.AdmitAt)
	var waitStarted, waitLogged time.Time // The current admission wait, and its last log line.
	sensitive := false
	for _, p := range prepared {
		sensitive = sensitive || p.sensitive
	}
	var tick <-chan time.Time
	if sensitive {
		ticker := time.NewTicker(time.Duration(batch.memory.PollMillis) * time.Millisecond)
		defer ticker.Stop()
		tick = ticker.C
	}
	ctxDone := ctx.Done()
	for {
		// Settle every pending stage whose outcome is already decided, then
		// start admitted ready stages up to the limits, in plan order.
		now := opts.Now()
		pending, waiting, settled := false, false, false
		var level PressureLevel
		var levelErr error
		sampled := false
		for i, p := range prepared {
			r := &result.Stages[i]
			if r.Status != "pending" {
				continue
			}
			if err := ctx.Err(); err != nil {
				r.Status = "cancelled"
				r.Error = err.Error()
				settled = true
				continue
			}
			wait := false
			for _, j := range p.deps {
				switch result.Stages[j].Status {
				case "rendered", "cache-hit":
				case "pending", "running":
					wait = true
				default:
					r.Status = "blocked"
					r.Error = "dependency did not complete: " + result.Stages[j].ID
				}
			}
			if r.Status != "pending" {
				settled = true
				continue
			}
			pending = true
			if wait || running == opts.Workers || (p.class != "" && byClass[p.class] >= batch.limits[p.class]) {
				continue
			}
			if p.sensitive {
				if !sampled {
					level, levelErr = opts.Pressure.Pressure()
					sampled = true
				}
				if levelErr != nil {
					r.Status = "failed"
					r.Error = "memory admission: " + levelErr.Error()
					settled = true
					continue
				}
				if level > admitAt {
					if waitingSince[i].IsZero() {
						waitingSince[i] = now
					}
					limit := time.Duration(batch.memory.AdmissionTimeoutSeconds) * time.Second
					if now.Sub(waitingSince[i]) >= limit {
						r.Status = "failed"
						r.AdmissionWaitMillis = now.Sub(waitingSince[i]).Milliseconds()
						r.Error = fmt.Sprintf("memory admission timed out after %s at %s pressure", limit, level)
						fmt.Fprintf(writer, "memory admission: %s gave up after %s at %s pressure (admits at %s)\n",
							r.ID, limit, level, admitAt)
						settled = true
						continue
					}
					waiting = true
					continue
				}
				if !waitingSince[i].IsZero() {
					r.AdmissionWaitMillis = now.Sub(waitingSince[i]).Milliseconds()
					fmt.Fprintf(writer, "memory admission: %s admitted at %s pressure after %s\n", r.ID, level,
						now.Sub(waitingSince[i]).Round(time.Second))
				}
			}
			r.Status = "running"
			running++
			if p.class != "" {
				byClass[p.class]++
			}
			stageCtx, cancel := context.WithCancelCause(ctx)
			cancels[i] = func() { cancel(errAborted) }
			go func(i int, stageCtx context.Context, cancel context.CancelCauseFunc) {
				defer cancel(nil)
				started := time.Now()
				if prepared[i].timeout > 0 {
					var stop context.CancelFunc
					stageCtx, stop = context.WithTimeout(stageCtx, prepared[i].timeout)
					defer stop()
				}
				var record processRecord
				req := prepared[i].request
				req.process = &record
				changed, err := render(stageCtx, root, req, writer, writer)
				done <- completion{index: i, changed: changed, err: err, elapsed: time.Since(started), process: record}
			}(i, stageCtx, cancel)
		}
		// A wait for memory admission is never silent: say so when it starts
		// and every AdmissionLogEvery while it lasts.
		if waiting {
			if waitStarted.IsZero() {
				waitStarted = now
			}
			if waitLogged.IsZero() || now.Sub(waitLogged) >= AdmissionLogEvery {
				n := 0
				for i := range prepared {
					if result.Stages[i].Status == "pending" && !waitingSince[i].IsZero() {
						n++
					}
				}
				fmt.Fprintf(writer, "memory admission: %d stage(s) waiting at %s pressure (admits at %s), %s elapsed, gives up at %s\n",
					n, level, admitAt, now.Sub(waitStarted).Round(time.Second),
					(time.Duration(batch.memory.AdmissionTimeoutSeconds) * time.Second))
				waitLogged = now
			}
		} else {
			waitStarted, waitLogged = time.Time{}, time.Time{}
		}
		if settled {
			// A stage decided in this pass may decide one examined earlier
			// (dependencies may name later stages): settle again first.
			continue
		}
		if running == 0 {
			if pending && !waiting {
				return result, fmt.Errorf("batch dependency scheduler made no progress")
			}
			if !pending {
				break
			}
		}
		select {
		case c := <-done:
			running--
			r := &result.Stages[c.index]
			if class := prepared[c.index].class; class != "" {
				byClass[class]--
			}
			cancels[c.index] = nil
			r.ElapsedMillis = c.elapsed.Milliseconds()
			r.ProcessGroup, r.GroupStopped, r.OrphansStopped = c.process.Group, c.process.GroupStopped, c.process.Orphans
			r.DescendantsRecorded, r.DescendantsStopped, r.Survivors = c.process.Descendants, c.process.DescendantsStopped, c.process.Survivors
			switch {
			case aborted[c.index]:
				r.Status = "aborted"
				r.Error = errAborted.Error()
			case c.err != nil:
				r.Status = "failed"
				r.Error = c.err.Error()
			case c.changed:
				r.Status = "rendered"
			default:
				r.Status = "cache-hit"
			}
		case <-tick:
			// Sustained critical pressure aborts running memory-sensitive stages.
			if batch.memory.AbortAfterSeconds == 0 {
				break
			}
			active := false
			for i, p := range prepared {
				active = active || (p.sensitive && result.Stages[i].Status == "running" && !aborted[i])
			}
			if !active {
				criticalSince = time.Time{}
				break
			}
			threshold := PressureCritical
			if batch.memory.AbortLevel == "warning" {
				threshold = PressureWarning
			}
			if l, err := opts.Pressure.Pressure(); err != nil || l < threshold {
				criticalSince = time.Time{}
				break
			}
			now := opts.Now()
			if criticalSince.IsZero() {
				criticalSince = now
			}
			if now.Sub(criticalSince) >= time.Duration(batch.memory.AbortAfterSeconds)*time.Second {
				for i, p := range prepared {
					if p.sensitive && result.Stages[i].Status == "running" && cancels[i] != nil && !aborted[i] {
						aborted[i] = true
						cancels[i]()
					}
				}
			}
		case <-ctxDone:
			ctxDone = nil // Running stages see the cancellation through their contexts.
		}
	}
	result.ElapsedMillis = opts.Now().Sub(start).Milliseconds()
	for _, r := range result.Stages {
		if r.Status != "rendered" && r.Status != "cache-hit" {
			return result, fmt.Errorf("batch incomplete; inspect stage results")
		}
	}
	return result, nil
}
