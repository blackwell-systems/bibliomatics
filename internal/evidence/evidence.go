// Package evidence records and rechecks a trusted verification run.
// Receipts are integrity records, not signatures, approvals or sandboxes.
package evidence

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"

	"github.com/blackwell-systems/technical-book-toolkit/internal/workspace"
)

type Plan struct {
	SchemaVersion int      `json:"schema_version"`
	Edition       string   `json:"edition"`
	Command       []string `json:"command"`
	Inputs        []string `json:"inputs"`
	Optional      []string `json:"optional_inputs"`
	Required      []string `json:"required_artifacts"`
}

type Receipt struct {
	SchemaVersion int               `json:"schema_version"`
	PlanSHA256    string            `json:"plan_sha256"`
	Edition       string            `json:"edition"`
	Command       []string          `json:"command"`
	Inputs        map[string]string `json:"inputs"`
	Artifacts     map[string]string `json:"artifacts"`
	ExitCode      *int              `json:"exit_code"`
	Failure       string            `json:"failure,omitempty"`
}

type Result struct {
	SchemaVersion   int      `json:"schema_version"`
	Status          string   `json:"status"`
	ReceiptSHA256   string   `json:"receipt_sha256,omitempty"`
	Edition         string   `json:"edition,omitempty"`
	Findings        []string `json:"findings"`
	FindingsOmitted int      `json:"findings_omitted,omitempty"`
}

func decode[T any](b []byte, dst *T) error {
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err := d.Decode(dst); err != nil {
		return err
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return fmt.Errorf("trailing JSON")
	}
	return nil
}

func validPath(p string) bool {
	return p != "" && p != "." && p != ".." && !strings.HasPrefix(p, "../") &&
		!strings.ContainsAny(p, "\\\x00:") && !filepath.IsAbs(p) && filepath.ToSlash(filepath.Clean(p)) == p
}

func validatePaths(paths []string) error {
	seen := map[string]bool{}
	for _, p := range paths {
		if !validPath(p) || seen[p] {
			return fmt.Errorf("invalid or duplicate path %q", p)
		}
		seen[p] = true
	}
	return nil
}

func digest(path string) (string, error) {
	return digestContext(context.Background(), path)
}

type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.readBudgeted(p)
}

func digestContext(ctx context.Context, path string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	i, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !i.Mode().IsRegular() {
		return "", fmt.Errorf("not a regular file: %s", path)
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err = io.Copy(h, contextReader{ctx: ctx, r: f}); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func readPlan(root workspace.Root, name string) (Plan, string, error) {
	return readPlanContext(context.Background(), root, name)
}

func readPlanContext(ctx context.Context, root workspace.Root, name string) (Plan, string, error) {
	var p Plan
	if !validPath(name) {
		return p, "", fmt.Errorf("invalid plan path")
	}
	path, err := root.Resolve("", name)
	if err != nil {
		return p, "", err
	}
	if !workspace.Regular(path) {
		return p, "", fmt.Errorf("expected regular plan file")
	}
	b, err := readLimited(ctx, path, 1<<20)
	if err != nil {
		return p, "", err
	}
	if err = decode(b, &p); err != nil {
		return p, "", err
	}
	if p.SchemaVersion != 1 || strings.TrimSpace(p.Edition) == "" || len(p.Inputs) == 0 || len(p.Required) == 0 {
		return p, "", fmt.Errorf("plan requires schema 1, edition, inputs and required artifacts")
	}
	if err = validatePaths(append(append([]string{}, p.Inputs...), p.Optional...)); err != nil {
		return p, "", err
	}
	if err = validatePaths(p.Required); err != nil {
		return p, "", err
	}
	if err = validateCommand(p.Command); err != nil {
		return p, "", err
	}
	hash := sha256.Sum256(b)
	return p, hex.EncodeToString(hash[:]), nil
}

func walk(ctx context.Context, root workspace.Root, name string, files map[string]string) error {
	path, err := root.Resolve("", name)
	if err != nil {
		return err
	}
	return filepath.WalkDir(path, func(path string, d fs.DirEntry, err error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err != nil {
			return err
		}
		rel, err := root.Relative(path)
		if err != nil {
			return err
		}
		if _, exists := files[rel]; exists {
			return fmt.Errorf("overlapping input: %s", rel)
		}
		if len(files) >= 100000 {
			return fmt.Errorf("evidence file limit exceeded")
		}
		if d.IsDir() {
			files[rel] = "directory"
			return nil
		}
		sha, err := digestContext(ctx, path)
		if err != nil {
			return err
		}
		files[rel] = sha
		return nil
	})
}

func snapshot(root workspace.Root, p Plan) (map[string]string, error) {
	return snapshotContext(context.Background(), root, p)
}

func snapshotContext(ctx context.Context, root workspace.Root, p Plan) (map[string]string, error) {
	files := map[string]string{}
	for _, name := range p.Inputs {
		if err := walk(ctx, root, name, files); err != nil {
			return nil, err
		}
	}
	for _, name := range p.Optional {
		if len(files) >= 100000 {
			return nil, fmt.Errorf("evidence file limit exceeded")
		}
		if _, ok := files[name]; ok {
			return nil, fmt.Errorf("overlapping optional input: %s", name)
		}
		path, err := root.Resolve("", name)
		if err != nil {
			return nil, err
		}
		sha, err := digestContext(ctx, path)
		if os.IsNotExist(err) {
			files[name] = "absent"
			continue
		}
		if err != nil {
			return nil, err
		}
		files[name] = sha
	}
	return files, nil
}

func artifactSnapshot(run string) (map[string]string, error) {
	return artifactSnapshotContext(context.Background(), run)
}

func artifactSnapshotContext(ctx context.Context, run string) (map[string]string, error) {
	path := filepath.Join(run, "artifacts")
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("expected artifact directory")
	}
	root, err := workspace.Open(path)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}
	files := map[string]string{}
	for _, entry := range entries {
		if err = walk(ctx, root, entry.Name(), files); err != nil {
			return nil, err
		}
	}
	return files, nil
}

func requiredMissing(p Plan, files map[string]string) []string {
	missing := []string{}
	for _, name := range p.Required {
		if sha, ok := files[name]; !ok || sha == "directory" || sha == "absent" || sha == "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855" {
			missing = append(missing, name)
		}
	}
	return missing
}

func changes(before, after map[string]string, label string) []string {
	out := []string{}
	for name, value := range before {
		if after[name] != value {
			out = append(out, label+" changed or missing: "+name)
		}
	}
	for name := range after {
		if _, ok := before[name]; !ok {
			out = append(out, label+" added: "+name)
		}
	}
	sort.Strings(out)
	return out
}

func validateCommand(command []string) error {
	count := 0
	for _, arg := range command {
		count += strings.Count(arg, "{output}")
	}
	if len(command) == 0 || command[0] == "" || count != 1 || strings.Contains(command[0], "{output}") {
		return fmt.Errorf("command requires exactly one {output} argument placeholder")
	}
	return nil
}

func inside(parent, child string) bool {
	return parent == child || strings.HasPrefix(child, parent+"/")
}

func runPath(root workspace.Root, name, planName string, p Plan) (string, error) {
	if !validPath(name) {
		return "", fmt.Errorf("invalid run directory")
	}
	for _, input := range append(append(append([]string{}, p.Inputs...), p.Optional...), planName) {
		if inside(input, name) || inside(name, input) {
			return "", fmt.Errorf("run directory overlaps input %s", input)
		}
	}
	return root.Resolve("", name)
}

func saveReceipt(dir string, r Receipt) error {
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".receipt-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(append(b, '\n'))
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), filepath.Join(dir, "receipt.json"))
}

// Run executes a trusted command with a single {output} placeholder. The command
// must create the artifact directory itself. Existing runs are never reused.
func Run(ctx context.Context, root workspace.Root, planName, name string, stdout, stderr io.Writer) error {
	p, planSHA, err := readPlan(root, planName)
	if err != nil {
		return err
	}
	dir, err := runPath(root, name, planName, p)
	if err != nil {
		return err
	}
	command := p.Command
	before, err := snapshot(root, p)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(dir), 0755); err != nil {
		return err
	}
	if err = os.Mkdir(dir, 0700); err != nil {
		return err
	}
	exitCode := -1
	r := Receipt{SchemaVersion: 1, PlanSHA256: planSHA, Edition: p.Edition, Command: append([]string{}, command...), Inputs: before, Artifacts: map[string]string{}, ExitCode: &exitCode}
	args := make([]string, len(command))
	for i, arg := range command {
		args[i] = strings.ReplaceAll(arg, "{output}", filepath.Join(dir, "artifacts"))
	}
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Dir, cmd.Stdout, cmd.Stderr = string(root), stdout, stderr
	err = cmd.Run()
	if err != nil {
		r.Failure = "command failed: " + err.Error()
		if e, ok := err.(*exec.ExitError); ok {
			exitCode = e.ExitCode()
		}
	} else {
		exitCode = 0
	}
	if ctx.Err() == nil {
		current, currentSHA, e := readPlan(root, planName)
		if e != nil || currentSHA != planSHA {
			r.Failure = "plan changed during verification"
		} else if after, e := snapshotContext(ctx, root, current); e != nil || !reflect.DeepEqual(before, after) {
			r.Failure = "inputs changed during verification"
		}
		if artifacts, e := artifactSnapshotContext(ctx, dir); e != nil {
			if r.Failure == "" {
				r.Failure = "artifact inspection failed: " + e.Error()
			}
		} else {
			r.Artifacts = artifacts
			if missing := requiredMissing(p, artifacts); len(missing) != 0 && r.Failure == "" {
				r.Failure = "missing or empty required artifacts: " + strings.Join(missing, ", ")
			}
		}
	}
	// Persist a failed receipt even after cancellation. Do not start a new
	// full artifact scan solely to describe a canceled run.
	if canceled := ctx.Err(); canceled != nil {
		r.Failure = "verification canceled: " + canceled.Error()
	}
	if err = saveReceipt(dir, r); err != nil {
		return err
	}
	if r.Failure != "" {
		return fmt.Errorf("%s", r.Failure)
	}
	return nil
}

func validHash(s string) bool {
	b, err := hex.DecodeString(s)
	return err == nil && len(b) == sha256.Size && s == strings.ToLower(s)
}

func validateSnapshot(m map[string]string, optional bool) error {
	if m == nil || len(m) > 100000 {
		return fmt.Errorf("invalid evidence snapshot")
	}
	for path, sha := range m {
		if !validPath(path) || (!validHash(sha) && sha != "directory" && !(optional && sha == "absent")) {
			return fmt.Errorf("invalid evidence snapshot entry %q", path)
		}
	}
	return nil
}

// Verify checks a receipt against the current plan, declared inputs and all
// artifacts. It does not execute the recorded command or authenticate authors.
func Verify(root workspace.Root, planName, name string) (Result, error) {
	return VerifyContext(context.Background(), root, planName, name)
}

// VerifyContext checks declared evidence without executing any command.
// Cancellation is an operation error, not a finding about evidence freshness.
func VerifyContext(ctx context.Context, root workspace.Root, planName, name string) (result Result, err error) {
	defer func() {
		if canceled := ctx.Err(); canceled != nil {
			result, err = Result{}, canceled
		}
	}()
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	result = Result{SchemaVersion: 1, Status: "incomplete", Findings: []string{}}
	p, sha, err := readPlanContext(ctx, root, planName)
	if err != nil {
		return result, err
	}
	dir, err := runPath(root, name, planName, p)
	if err != nil {
		return result, err
	}
	receipt := filepath.Join(dir, "receipt.json")
	if _, err = os.Lstat(receipt); os.IsNotExist(err) {
		result.Findings = append(result.Findings, "no completed receipt")
		return result, nil
	}
	b, err := readLimited(ctx, receipt, maxReceiptRead)
	if err != nil {
		return result, err
	}
	hash := sha256.Sum256(b)
	result.ReceiptSHA256 = hex.EncodeToString(hash[:])
	var r Receipt
	if err = decode(b, &r); err != nil {
		return result, err
	}
	if r.SchemaVersion != 1 || !validHash(r.PlanSHA256) || r.Edition == "" || r.Inputs == nil || r.Artifacts == nil || len(r.Command) == 0 || r.ExitCode == nil || *r.ExitCode < -1 || (*r.ExitCode != 0 && r.Failure == "") {
		return result, fmt.Errorf("invalid evidence receipt")
	}
	if err = validateCommand(r.Command); err != nil {
		return result, err
	}
	if err = validateSnapshot(r.Inputs, true); err != nil {
		return result, err
	}
	if err = validateSnapshot(r.Artifacts, false); err != nil {
		return result, err
	}
	result.Edition = r.Edition
	if r.Failure != "" {
		result.Status = "failed"
		result.Findings = append(result.Findings, r.Failure)
		return result, nil
	}
	result.Status = "current"
	if sha != r.PlanSHA256 || p.Edition != r.Edition || !reflect.DeepEqual(p.Command, r.Command) {
		result.Findings = append(result.Findings, "plan, edition or command changed")
	}
	current, err := snapshotContext(ctx, root, p)
	if errors.Is(err, ErrReadBudget) {
		return Result{}, err
	}
	if err != nil {
		result.Findings = append(result.Findings, "input inspection failed: "+err.Error())
	} else {
		result.Findings = append(result.Findings, changes(r.Inputs, current, "input")...)
	}
	artifacts, err := artifactSnapshotContext(ctx, dir)
	if errors.Is(err, ErrReadBudget) {
		return Result{}, err
	}
	if err != nil {
		result.Findings = append(result.Findings, "artifact inspection failed: "+err.Error())
	} else {
		result.Findings = append(result.Findings, changes(r.Artifacts, artifacts, "artifact")...)
		for _, name := range requiredMissing(p, artifacts) {
			result.Findings = append(result.Findings, "required artifact missing: "+name)
		}
	}
	if len(result.Findings) > 0 {
		result.Status = "stale"
	}
	return result, nil
}

// ValidateReportOutputs restricts bound dashboard output to new or existing
// regular paths in the trusted workspace outside all sealed inputs and run data.
func ValidateReportOutputs(root workspace.Root, planName, name string, outputs ...string) error {
	p, _, err := readPlan(root, planName)
	if err != nil {
		return err
	}
	if _, err = runPath(root, name, planName, p); err != nil {
		return err
	}
	protected := append(append(append([]string{}, p.Inputs...), p.Optional...), planName, name)
	for _, output := range outputs {
		abs, err := filepath.Abs(output)
		if err != nil {
			return err
		}
		rel, err := root.Relative(abs)
		if err != nil || !validPath(rel) {
			return fmt.Errorf("bound report output must be within workspace: %s", output)
		}
		for _, path := range protected {
			if inside(path, rel) || inside(rel, path) {
				return fmt.Errorf("bound report output overlaps protected path %s", path)
			}
		}
		resolved, err := root.Resolve("", rel)
		if err != nil {
			return err
		}
		if info, err := os.Lstat(resolved); err == nil {
			if !info.Mode().IsRegular() {
				return fmt.Errorf("report output is not a regular file")
			}
		} else if !os.IsNotExist(err) {
			return err
		}
		protected = append(protected, rel)
	}
	return nil
}
