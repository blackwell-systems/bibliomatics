// Package cache runs trusted render commands against content-addressed inputs.
package cache

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/blackwell-systems/bibliomatics/internal/workspace"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type Request struct {
	Inputs         []string
	OptionalInputs []string
	Output         string
	Command        []string
	Identity       string
	Force          bool
	// Produce, when set, writes the output in this process instead of running
	// Command, which then only describes the producer in the cache key (it
	// still needs exactly one {output} placeholder). Produce receives the
	// staged path; the result is published like a command's.
	Produce func(ctx context.Context, output string) error
	// process, when set, receives what the command's process ownership did.
	process *processRecord
}

// processRecord describes the processes one render command started.
type processRecord struct {
	// Group is the command's process group (its leader's PID on Linux and macOS).
	Group int
	// GroupStopped reports that group members were still running after the
	// leader exited and were stopped.
	GroupStopped bool
	// Orphans counts orphaned descendants (on Linux, including detached
	// browsers) stopped when this command ended.
	Orphans int
	// Descendants counts descendants recorded while the command ran;
	// DescendantsStopped those still alive (same PID and start time) when it
	// ended, which were then stopped; Survivors those alive after SIGKILL.
	Descendants        int
	DescendantsStopped int
	Survivors          []int
}

var (
	// spawnMu orders process starts against orphan sweeps, and liveChildren
	// holds the render commands this process is still waiting for.
	spawnMu       sync.Mutex
	liveChildren  = map[int]bool{}
	subreaperOnce sync.Once
	// subreaperActive reports that orphaned descendants are reparented here (Linux).
	subreaperActive bool
)

// stopGrace is how long a cancelled or finished entry's process group, and
// any orphan, has to exit after SIGTERM before it receives SIGKILL.
var stopGrace = 10 * time.Second

// processOwnership names what cancellation and cleanup can reach on this host.
func processOwnership() string {
	switch {
	case subreaperActive:
		return "group+subreaper"
	case groupsSupported:
		return "group"
	}
	return "command"
}

type record struct {
	Key          string `json:"key"`
	OutputSHA256 string `json:"output_sha256"`
}

func digest(path string) (string, error) {
	if !workspace.Regular(path) {
		return "", fmt.Errorf("not a regular file: %s", path)
	}
	f, e := os.Open(path)
	if e != nil {
		return "", e
	}
	defer f.Close()
	h := sha256.New()
	if _, e = io.Copy(h, f); e != nil {
		return "", e
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
func fingerprint(root workspace.Root, req Request) (string, error) {
	files := map[string]string{}
	for _, name := range req.Inputs {
		p, e := root.Resolve("", name)
		if e != nil {
			return "", e
		}
		e = filepath.WalkDir(p, func(path string, d fs.DirEntry, e error) error {
			if e != nil {
				return e
			}
			if d.Type()&os.ModeSymlink != 0 {
				return fmt.Errorf("symlink input unsupported: %s", path)
			}
			if d.IsDir() {
				return nil
			}
			if !d.Type().IsRegular() {
				return fmt.Errorf("non-regular input: %s", path)
			}
			rel, e := root.Relative(path)
			if e != nil {
				return e
			}
			files[rel], e = digest(path)
			return e
		})
		if e != nil {
			return "", e
		}
	}
	optional := map[string]string{}
	for _, name := range req.OptionalInputs {
		p, err := root.Resolve("", name)
		if err != nil {
			return "", err
		}
		rel, err := root.Relative(p)
		if err != nil {
			return "", err
		}
		if _, exists := files[rel]; exists {
			return "", fmt.Errorf("input declared both required and optional: %s", rel)
		}
		info, err := os.Lstat(p)
		if os.IsNotExist(err) {
			optional[rel] = "absent"
			continue
		}
		if err != nil {
			return "", err
		}
		if !info.Mode().IsRegular() {
			return "", fmt.Errorf("optional input is not a regular file: %s", rel)
		}
		sha, err := digest(p)
		if err != nil {
			return "", err
		}
		optional[rel] = sha
	}
	b, e := json.Marshal(struct {
		Inputs   map[string]string `json:"inputs"`
		Optional map[string]string `json:"optional"`
		Command  []string          `json:"command"`
		Identity string            `json:"identity"`
	}{files, optional, req.Command, req.Identity})
	if e != nil {
		return "", e
	}
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:]), nil
}

// runOwned runs a render command and then stops everything it left behind:
// members of its process group; every descendant recorded while it ran and
// still alive with the same start time (this reaches a browser that left the
// group with setsid and was reparented, on macOS too); and on Linux any
// orphaned descendant reparented to this process (a child subreaper there).
func runOwned(cmd *exec.Cmd, record *processRecord) error {
	subreaperOnce.Do(func() { subreaperActive = enableSubreaper() })
	spawnMu.Lock()
	err := cmd.Start()
	if err == nil {
		liveChildren[cmd.Process.Pid] = true
	}
	spawnMu.Unlock()
	if err != nil {
		return err
	}
	pid := cmd.Process.Pid
	tracker := trackDescendants(pid)
	err = cmd.Wait()
	recorded := tracker.finish()
	spawnMu.Lock()
	delete(liveChildren, pid)
	spawnMu.Unlock()
	stopped := stopGroup(pid)
	orphans := sweepOrphans()
	signalled, survivors := stopRecorded(recorded)
	if record != nil {
		record.Group, record.GroupStopped, record.Orphans = pid, stopped, orphans
		record.Descendants, record.DescendantsStopped, record.Survivors = len(recorded), signalled, survivors
	}
	return err
}

func Render(ctx context.Context, root workspace.Root, req Request, stdout, stderr io.Writer) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	output, err := root.Resolve("", req.Output)
	if err != nil {
		return false, err
	}
	if err := checkLockPaths(root, req); err != nil {
		return false, err
	}
	unlock, err := lockWorkspace(root, false)
	if err != nil {
		return false, err
	}
	defer unlock()
	release, err := lockOutput(root, output)
	if err != nil {
		return false, err
	}
	defer release()
	return render(ctx, root, req, stdout, stderr)
}

func render(ctx context.Context, root workspace.Root, req Request, stdout, stderr io.Writer) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if len(req.Inputs) == 0 || req.Identity == "" || len(req.Command) == 0 {
		return false, fmt.Errorf("inputs, command and toolchain identity required")
	}
	count := 0
	for _, s := range req.Command {
		count += strings.Count(s, "{output}")
	}
	if count != 1 {
		return false, fmt.Errorf("command needs exactly one {output} placeholder")
	}
	output, e := root.Resolve("", req.Output)
	if e != nil {
		return false, e
	}
	meta, e := root.Resolve("", req.Output+".cache.json")
	if e != nil {
		return false, e
	}
	for _, n := range append(append([]string{}, req.Inputs...), req.OptionalInputs...) {
		p, e := root.Resolve("", n)
		if e != nil {
			return false, e
		}
		for _, target := range []string{output, meta} {
			rel, e := filepath.Rel(p, target)
			if e == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				return false, fmt.Errorf("output must not be inside an input")
			}
		}
	}
	key, e := fingerprint(root, req)
	if e != nil {
		return false, e
	}
	if !req.Force && workspace.Regular(output) && workspace.Regular(meta) {
		b, e := os.ReadFile(meta)
		if e == nil {
			var prior record
			if json.Unmarshal(b, &prior) == nil && prior.Key == key {
				hash, e := digest(output)
				if e == nil && hash == prior.OutputSHA256 {
					return false, nil
				}
			}
		}
	}
	if e = os.MkdirAll(filepath.Dir(output), 0755); e != nil {
		return false, e
	}
	stage, e := os.MkdirTemp(filepath.Dir(output), ".booktool-render-")
	if e != nil {
		return false, e
	}
	defer os.RemoveAll(stage)
	staged := filepath.Join(stage, filepath.Base(output))
	if req.Produce != nil {
		if e = req.Produce(ctx, staged); e != nil {
			return false, e
		}
	} else {
		args := make([]string, len(req.Command))
		for i, s := range req.Command {
			args[i] = strings.ReplaceAll(s, "{output}", staged)
		}
		cmd := exec.CommandContext(ctx, args[0], args[1:]...)
		configureRenderProcess(cmd)
		cmd.Dir = string(root)
		cmd.Stdout = stdout
		cmd.Stderr = stderr
		if e = runOwned(cmd, req.process); e != nil {
			return false, e
		}
	}
	if e = ctx.Err(); e != nil {
		return false, e
	}
	info, e := os.Lstat(staged)
	if e != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return false, fmt.Errorf("renderer did not create a nonempty regular output")
	}
	current, e := fingerprint(root, req)
	if e != nil {
		return false, e
	}
	if current != key {
		return false, fmt.Errorf("render inputs changed during rendering")
	}
	hash, e := digest(staged)
	if e != nil {
		return false, e
	}
	b, e := json.MarshalIndent(record{key, hash}, "", "  ")
	if e != nil {
		return false, e
	}
	stagedMeta := filepath.Join(stage, filepath.Base(meta))
	if e = os.WriteFile(stagedMeta, append(b, '\n'), 0600); e != nil {
		return false, e
	}
	if e = ctx.Err(); e != nil {
		return false, e
	}
	if e = os.Rename(staged, output); e != nil {
		return false, e
	}
	if e = os.Rename(stagedMeta, meta); e != nil {
		return false, e
	}
	return true, nil
}
