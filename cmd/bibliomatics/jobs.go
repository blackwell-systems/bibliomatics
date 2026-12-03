package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"

	"github.com/blackwell-systems/bibliomatics/internal/operations"
)

func jobsCommand(args []string, out, errOut io.Writer) int {
	if len(args) > 0 && args[0] == "preflight" {
		return jobsPodmanPreflight(args[1:], out, errOut)
	}
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" || args[0] == "help" {
		fmt.Fprintln(out, "Usage: bibliomatics jobs <init|input|run|list|status|result|reconcile|preflight> [options]\nLinux-only operator preview; fixed parser profile, exclusive foreground store.")
		if len(args) == 0 {
			return 2
		}
		return 0
	}
	action := args[0]
	switch action {
	case "init", "input", "run", "list", "status", "result", "reconcile":
	default:
		fmt.Fprintln(errOut, "jobs: unknown action")
		return 2
	}
	f := flag.NewFlagSet("jobs "+action, flag.ContinueOnError)
	f.SetOutput(errOut)
	opts := bindJobsFlags(f, action)
	if err := f.Parse(args[1:]); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	cfg, profile, inputs, allow := *opts.cfg, opts.profile, *opts.inputs, opts.allow
	id, input, key := *opts.id, *opts.input, *opts.key
	if f.NArg() != 0 || cfg.Root == "" || cfg.Store == "" || cfg.ImageID == "" || cfg.Entry == "" || len(inputs) == 0 || *allow != "parse" ||
		((action == "status" || action == "result" || action == "reconcile") && id == "") ||
		(action == "run" && (input == "" || key == "")) {
		fmt.Fprintln(errOut, "jobs: explicit root, store, image-id, entry, input and --allow parse required; supply action-specific options")
		return 2
	}
	if cfg.Backend == "podman" {
		if cfg.RuntimeMount == "" || *profile == "" {
			fmt.Fprintln(errOut, "jobs: Podman requires --runtime-mount and --podman-profile")
			return 2
		}
		report, err := readPodmanProfile(*profile)
		if err != nil {
			return fail(errOut, "jobs profile", err)
		}
		cfg.PodmanReport = &report
	} else if (cfg.Backend != "" && cfg.Backend != "docker") || cfg.RuntimeMount != "" || *profile != "" {
		fmt.Fprintln(errOut, "jobs: unsupported backend or incompatible Podman options")
		return 2
	}
	cfg.Inputs, cfg.AllowParse = []string(inputs), true
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	emit := func(value any) int {
		if err := json.NewEncoder(out).Encode(value); err != nil {
			return fail(errOut, "jobs", err)
		}
		return 0
	}
	if action == "init" {
		info, err := operations.InitOperator(ctx, cfg)
		if err != nil {
			return fail(errOut, "jobs init", err)
		}
		return emit(info)
	}
	s, err := operations.OpenOperator(cfg)
	if err != nil {
		return fail(errOut, "jobs", err)
	}
	defer s.Close()
	var value any
	switch action {
	case "input":
		value, err = s.Input(ctx)
	case "list":
		value, err = s.List()
	case "status":
		value, err = s.Status(id)
	case "result":
		value, err = s.Result(ctx, id)
	case "reconcile":
		value, err = s.Reconcile(ctx, id)
	case "run":
		var run operations.RunOutcome
		run, err = s.Run(ctx, input, key)
		if run.Job.ID != "" {
			if code := emit(run); code != 0 {
				return code
			}
		}
		if err != nil {
			return fail(errOut, "jobs run", err)
		}
		if run.Job.State != operations.Succeeded {
			return 1
		}
		return 0
	}
	if err != nil {
		return fail(errOut, "jobs "+action, err)
	}
	return emit(value)
}

func jobsPodmanPreflight(args []string, out, errOut io.Writer) int {
	f := flag.NewFlagSet("jobs preflight", flag.ContinueOnError)
	f.SetOutput(errOut)
	opts := bindPreflightFlags(f)
	if err := f.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	backend, cfg := opts.backend, *opts.cfg
	if f.NArg() != 0 || *backend != "podman" || cfg.Mount == "" || cfg.ImageID == "" {
		fmt.Fprintln(errOut, "jobs preflight: explicit --backend podman, --runtime-mount and --image-id required")
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	report, err := operations.InspectPodmanOperator(ctx, cfg)
	if err != nil {
		return fail(errOut, "jobs preflight", err)
	}
	if err := json.NewEncoder(out).Encode(report); err != nil {
		return fail(errOut, "jobs preflight", err)
	}
	return 0
}

// Bound local operator configuration bytes and reject unknown or trailing
// JSON fields. This file never grants authority to remote requests.
func readPodmanProfile(path string) (operations.PodmanPreflightReport, error) {
	var report operations.PodmanPreflightReport
	st, err := os.Lstat(path)
	if err != nil {
		return report, err
	}
	if !st.Mode().IsRegular() || st.Size() <= 0 || st.Size() > 16<<10 {
		return report, operations.ErrInvalid
	}
	f, err := os.Open(path)
	if err != nil {
		return report, err
	}
	defer f.Close()
	actual, err := f.Stat()
	if err != nil || !os.SameFile(st, actual) {
		return report, operations.ErrInvalid
	}
	raw, err := io.ReadAll(io.LimitReader(f, (16<<10)+1))
	if err != nil || len(raw) > 16<<10 {
		return report, operations.ErrInvalid
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&report); err != nil {
		return report, err
	}
	var trailing any
	if err := d.Decode(&trailing); err != io.EOF {
		return report, operations.ErrInvalid
	}
	return report, nil
}

type cliJobOptions struct {
	cfg     *operations.OperatorConfig
	profile *string
	inputs  *values
	allow   *string
	id      *string
	input   *string
	key     *string
}

func bindJobsFlags(f *flag.FlagSet, action string) cliJobOptions {
	var cfg operations.OperatorConfig
	f.StringVar(&cfg.Backend, "backend", "", "explicit backend: docker (default) or podman")
	f.StringVar(&cfg.RuntimeMount, "runtime-mount", "", "Podman dedicated private runtime filesystem")
	profile := f.String("podman-profile", "", "pinned JSON report from jobs preflight")
	f.StringVar(&cfg.Root, "root", "", "operator-selected book root")
	f.StringVar(&cfg.Store, "store", "", "absolute private store path outside the book")
	f.StringVar(&cfg.ImageID, "image-id", "", "reviewed immutable local parser image ID")
	f.StringVar(&cfg.Entry, "entry", "", "fixed AsciiDoc entry")
	var inputs values
	f.Var(&inputs, "input", "explicit relative input file (repeatable)")
	allow := f.String("allow", "", "explicit operator authority: parse")
	var id, input, key string
	switch action {
	case "status", "result", "reconcile":
		f.StringVar(&id, "id", "", "exact job ID")
	case "run":
		f.StringVar(&input, "input-sha256", "", "expected input fingerprint")
		f.StringVar(&key, "key", "", "idempotency key (16–128 ASCII letters, digits, underscores or hyphens)")
	}
	return cliJobOptions{cfg: &cfg, profile: profile, inputs: &inputs, allow: allow, id: &id, input: &input, key: &key}
}

type cliPreflightOptions struct {
	backend *string
	cfg     *operations.PodmanPreflightConfig
}

func bindPreflightFlags(f *flag.FlagSet) cliPreflightOptions {
	backend := f.String("backend", "", "explicit diagnostic backend: podman")
	var cfg operations.PodmanPreflightConfig
	f.StringVar(&cfg.Mount, "runtime-mount", "", "dedicated private runtime filesystem")
	f.StringVar(&cfg.ImageID, "image-id", "", "reviewed immutable local parser image ID")
	return cliPreflightOptions{backend: backend, cfg: &cfg}
}
