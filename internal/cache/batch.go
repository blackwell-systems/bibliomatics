package cache

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/blackwell-systems/bibliomatics/internal/workspace"
)

// BatchPlan is a trusted, local build description. Stages appear in dependency
// order. It is not an evidence plan, a sandbox, or a publication approval.
type BatchPlan struct {
	SchemaVersion int          `json:"schema_version"`
	Stages        []BatchStage `json:"stages"`
}

type BatchStage struct {
	ID             string   `json:"id"`
	DependsOn      []string `json:"depends_on,omitempty"`
	Inputs         []string `json:"inputs"`
	OptionalInputs []string `json:"optional_inputs,omitempty"`
	Output         string   `json:"output"`
	Command        []string `json:"command"`
	Identity       string   `json:"identity"`
	TimeoutSeconds int      `json:"timeout_seconds,omitempty"`
}

type StageResult struct {
	ID            string `json:"id"`
	Status        string `json:"status"`
	ElapsedMillis int64  `json:"elapsed_ms"`
	Error         string `json:"error,omitempty"`
}

type BatchResult struct {
	SchemaVersion int           `json:"schema_version"`
	ElapsedMillis int64         `json:"elapsed_ms"`
	Stages        []StageResult `json:"stages"`
}

type preparedStage struct {
	request Request
	deps    []int
	timeout time.Duration
}

func containsPath(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func overlap(a, b string) bool {
	return containsPath(a, b) || containsPath(b, a)
}

// Validate the entire plan before starting any command. Generated inputs must
// name the exact output of an explicit predecessor. Broad input directories
// containing another stage's output are deliberately unsupported.
func prepareBatch(root workspace.Root, plan BatchPlan, force bool) ([]preparedStage, error) {
	if plan.SchemaVersion != 1 || len(plan.Stages) == 0 || len(plan.Stages) > 4096 {
		return nil, fmt.Errorf("batch requires schema version 1 and 1–4096 stages")
	}
	ids := make(map[string]int)
	outputs := make([]string, len(plan.Stages))
	metas := make([]string, len(plan.Stages))
	for i, s := range plan.Stages {
		if s.ID == "" || strings.TrimSpace(s.ID) != s.ID {
			return nil, fmt.Errorf("invalid stage ID at %d", i)
		}
		if _, ok := ids[s.ID]; ok {
			return nil, fmt.Errorf("duplicate stage ID %q", s.ID)
		}
		ids[s.ID] = i
		var err error
		outputs[i], err = root.Resolve("", s.Output)
		if err != nil {
			return nil, fmt.Errorf("stage %s: %w", s.ID, err)
		}
		if outputs[i] == string(root) {
			return nil, fmt.Errorf("stage %s: output is workspace root", s.ID)
		}
		metas[i], err = root.Resolve("", s.Output+".cache.json")
		if err != nil {
			return nil, err
		}
		for j := 0; j < i; j++ {
			for _, a := range []string{outputs[i], metas[i]} {
				for _, b := range []string{outputs[j], metas[j]} {
					if overlap(a, b) {
						return nil, fmt.Errorf("overlapping outputs for %s and %s", s.ID, plan.Stages[j].ID)
					}
				}
			}
		}
		if overlap(outputs[i], metas[i]) {
			return nil, fmt.Errorf("stage %s: output overlaps cache metadata", s.ID)
		}
	}
	prepared := make([]preparedStage, len(plan.Stages))
	for i, s := range plan.Stages {
		p := &prepared[i]
		if s.TimeoutSeconds < 0 || s.TimeoutSeconds > 86400 {
			return nil, fmt.Errorf("stage %s: timeout_seconds must be between 0 and 86400", s.ID)
		}
		p.timeout = time.Duration(s.TimeoutSeconds) * time.Second
		p.request = Request{Inputs: append([]string(nil), s.Inputs...), OptionalInputs: append([]string(nil), s.OptionalInputs...), Output: s.Output, Command: append([]string(nil), s.Command...), Identity: s.Identity, Force: force}
		deps := map[int]bool{}
		for _, id := range s.DependsOn {
			j, ok := ids[id]
			if !ok || j >= i || deps[j] {
				return nil, fmt.Errorf("stage %s: dependency %q must be unique and precede the stage", s.ID, id)
			}
			deps[j] = true
			p.deps = append(p.deps, j)
			p.request.Inputs = append(p.request.Inputs, plan.Stages[j].Output)
		}
		if err := checkLockPaths(root, p.request); err != nil {
			return nil, fmt.Errorf("stage %s: %w", s.ID, err)
		}
		count := 0
		for _, arg := range s.Command {
			count += strings.Count(arg, "{output}")
		}
		if len(p.request.Inputs) == 0 || s.Identity == "" || len(s.Command) == 0 || s.Command[0] == "" || count != 1 {
			return nil, fmt.Errorf("stage %s: inputs, identity, command and exactly one output placeholder required", s.ID)
		}
		for group, inputs := range [][]string{p.request.Inputs, p.request.OptionalInputs} {
			for _, name := range inputs {
				path, err := root.Resolve("", name)
				if err != nil {
					return nil, fmt.Errorf("stage %s: %w", s.ID, err)
				}
				for j := range outputs {
					if overlap(path, metas[j]) || (overlap(path, outputs[j]) && !(group == 0 && deps[j] && path == outputs[j])) {
						return nil, fmt.Errorf("stage %s: input %q overlaps output or metadata of %s without an exact required dependency", s.ID, name, plan.Stages[j].ID)
					}
				}
			}
		}
	}
	return prepared, nil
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

// RunBatch executes dependency-ready stages through a bounded worker pool. A
// stage starts as soon as a worker is free and every dependency has rendered
// or hit the cache, so one slow stage does not hold back other ready work. A
// failed stage blocks its dependents, but independent work remains eligible.
// Reports retain plan order. Each artifact is still published by Render and
// its cache checks. A batch holds exclusive workspace ownership. Commands must
// isolate all undeclared scratch state themselves and must not invoke
// render-cache recursively.
func RunBatch(ctx context.Context, root workspace.Root, plan BatchPlan, workers int, force bool, logs io.Writer) (BatchResult, error) {
	result := BatchResult{SchemaVersion: 1}
	if workers < 1 || workers > 16 {
		return result, fmt.Errorf("workers must be between 1 and 16")
	}
	prepared, err := prepareBatch(root, plan, force)
	if err != nil {
		return result, err
	}
	unlock, err := lockWorkspace(root, true)
	if err != nil {
		return result, err
	}
	defer unlock()
	start := time.Now()
	result.Stages = make([]StageResult, len(prepared))
	for i, s := range plan.Stages {
		result.Stages[i] = StageResult{ID: s.ID, Status: "pending"}
	}
	writer := &lockedWriter{w: logs}
	type completion struct {
		index   int
		changed bool
		err     error
		elapsed time.Duration
	}
	done := make(chan completion)
	running := 0
	for {
		// Settle every pending stage whose outcome is already decided, then
		// start ready stages up to the worker limit, in plan order.
		pending := false
		for i, p := range prepared {
			r := &result.Stages[i]
			if r.Status != "pending" {
				continue
			}
			if err := ctx.Err(); err != nil {
				r.Status = "cancelled"
				r.Error = err.Error()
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
				continue
			}
			pending = true
			if wait || running == workers {
				continue
			}
			r.Status = "running"
			running++
			go func(i int) {
				started := time.Now()
				stageCtx := ctx
				if prepared[i].timeout > 0 {
					var cancel context.CancelFunc
					stageCtx, cancel = context.WithTimeout(ctx, prepared[i].timeout)
					defer cancel()
				}
				changed, err := render(stageCtx, root, prepared[i].request, writer, writer)
				done <- completion{index: i, changed: changed, err: err, elapsed: time.Since(started)}
			}(i)
		}
		if running == 0 {
			if pending {
				return result, fmt.Errorf("batch dependency scheduler made no progress")
			}
			break
		}
		c := <-done
		running--
		r := &result.Stages[c.index]
		r.ElapsedMillis = c.elapsed.Milliseconds()
		switch {
		case c.err != nil:
			r.Status = "failed"
			r.Error = c.err.Error()
		case c.changed:
			r.Status = "rendered"
		default:
			r.Status = "cache-hit"
		}
	}
	result.ElapsedMillis = time.Since(start).Milliseconds()
	for _, r := range result.Stages {
		if r.Status != "rendered" && r.Status != "cache-hit" {
			return result, fmt.Errorf("batch incomplete; inspect stage results")
		}
	}
	return result, nil
}
