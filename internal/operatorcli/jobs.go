// Package operatorcli shares the trusted foreground job CLI between launchers.
package operatorcli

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

type initializer func(context.Context, operations.OperatorConfig) (operations.StoreInfo, error)
type opener func(context.Context, operations.OperatorConfig) (*operations.OperatorSession, error)

// RunFilesystem retains the default operator's existing command semantics.
func RunFilesystem(args []string, out, errOut io.Writer) int {
	return run(args, out, errOut, "", operations.InitOperator, func(_ context.Context, c operations.OperatorConfig) (*operations.OperatorSession, error) {
		return operations.OpenOperator(c)
	})
}

// RunSQLite uses only the reviewed mount-bound Docker profile. The caller
// must supply the compiled-in SQLite factory; no user plugin loading exists.
func RunSQLite(args []string, out, errOut io.Writer, factory operations.LocalStateProviderFactory) int {
	if factory == nil {
		return fail(errOut, "jobs", operations.ErrInvalid)
	}
	return run(args, out, errOut, "sqlite", func(ctx context.Context, c operations.OperatorConfig) (operations.StoreInfo, error) {
		return operations.InitExperimentalBoundedLocalProvider(ctx, c, factory)
	}, func(ctx context.Context, c operations.OperatorConfig) (*operations.OperatorSession, error) {
		return operations.OpenExperimentalBoundedLocalProvider(ctx, c, factory)
	})
}

// PostgresLauncher supplies trusted connection configuration only after the
// shared CLI has validated an explicit provider and action. No agent input
// selects a factory, endpoint, or database credential.
type PostgresLauncher func() (string, operations.LocalStateProviderFactory, error)

func RunPostgres(args []string, out, errOut io.Writer, load PostgresLauncher) int {
	if load == nil {
		return fail(errOut, "jobs", operations.ErrInvalid)
	}
	return run(args, out, errOut, "postgres", func(ctx context.Context, c operations.OperatorConfig) (operations.StoreInfo, error) {
		deployment, factory, err := load()
		if err != nil {
			return operations.StoreInfo{}, err
		}
		return operations.InitExperimentalPostgresProvider(ctx, c, deployment, factory)
	}, func(ctx context.Context, c operations.OperatorConfig) (*operations.OperatorSession, error) {
		deployment, factory, err := load()
		if err != nil {
			return nil, err
		}
		return operations.OpenExperimentalPostgresProvider(ctx, c, deployment, factory)
	})
}

// AWSLauncher loads a trusted fixed deployment only after explicit CLI
// validation. It is internal, not a transport-selectable provider registry.
type AWSLauncher func() (func(context.Context, operations.OperatorConfig) (operations.StoreInfo, error), func(context.Context, operations.OperatorConfig) (*operations.OperatorSession, error), error)

func RunAWS(args []string, out, errOut io.Writer, load AWSLauncher) int {
	if load == nil {
		return fail(errOut, "jobs", operations.ErrInvalid)
	}
	return run(args, out, errOut, "aws", func(ctx context.Context, c operations.OperatorConfig) (operations.StoreInfo, error) {
		init, _, err := load()
		if err != nil || init == nil {
			return operations.StoreInfo{}, operations.ErrDenied
		}
		return init(ctx, c)
	}, func(ctx context.Context, c operations.OperatorConfig) (*operations.OperatorSession, error) {
		_, open, err := load()
		if err != nil || open == nil {
			return nil, operations.ErrDenied
		}
		return open(ctx, c)
	})
}

func run(args []string, out, errOut io.Writer, providerKind string, init initializer, open opener) (code int) {
	// Do not expose provider SDK errors (which can include deployment details).
	reportFailure := func(w io.Writer, cmd string, err error) int {
		if providerKind == "aws" {
			return fail(w, cmd, operations.ErrQuarantined)
		}
		return fail(w, cmd, err)
	}
	if len(args) > 0 && args[0] == "preflight" {
		if providerKind != "" {
			fmt.Fprintln(errOut, "jobs: experimental database previews support only Docker")
			return 2
		}
		return jobsPodmanPreflight(args[1:], out, errOut)
	}
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" || args[0] == "help" {
		if providerKind != "" {
			fmt.Fprintf(out, "Usage: bibliomatics-%s jobs <init|input|run|list|status|result|reconcile> --state-provider %s [options]\nExperimental Linux preview; Docker only.\n", providerKind, providerKind)
		} else {
			fmt.Fprintln(out, "Usage: bibliomatics jobs <init|input|run|list|status|result|reconcile|preflight> [options]\nLinux-only operator preview; fixed parser profile, exclusive foreground store.")
		}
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
	var provider string
	if providerKind != "" {
		f.StringVar(&provider, "state-provider", "", "explicit experimental state provider: "+providerKind)
	}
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
	if providerKind != "" && (provider != providerKind || (cfg.Backend != "" && cfg.Backend != "docker")) {
		fmt.Fprintf(errOut, "jobs: experimental preview requires --state-provider %s and Docker\n", providerKind)
		return 2
	}
	if cfg.Backend == "podman" {
		if cfg.RuntimeMount == "" || *profile == "" {
			fmt.Fprintln(errOut, "jobs: Podman requires --runtime-mount and --podman-profile")
			return 2
		}
		report, err := readPodmanProfile(*profile)
		if err != nil {
			return reportFailure(errOut, "jobs profile", err)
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
			return reportFailure(errOut, "jobs", err)
		}
		return 0
	}
	if action == "init" {
		info, err := init(ctx, cfg)
		if err != nil {
			return reportFailure(errOut, "jobs init", err)
		}
		return emit(info)
	}
	s, err := open(ctx, cfg)
	if err != nil {
		return reportFailure(errOut, "jobs", err)
	}
	defer func() {
		if err := s.Close(); err != nil && code == 0 {
			code = reportFailure(errOut, "jobs close", err)
		}
	}()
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
			return reportFailure(errOut, "jobs run", err)
		}
		if run.Job.State != operations.Succeeded {
			return 1
		}
		return 0
	}
	if err != nil {
		return reportFailure(errOut, "jobs "+action, err)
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

// BindJobsFlags and BindPreflightFlags expose the actual standard CLI
// registrations to its metadata-only discovery system, without dispatch.
func BindJobsFlags(f *flag.FlagSet, action string) { bindJobsFlags(f, action) }
func BindPreflightFlags(f *flag.FlagSet)           { bindPreflightFlags(f) }

type values []string

func (v *values) String() string     { return fmt.Sprint([]string(*v)) }
func (v *values) Set(s string) error { *v = append(*v, s); return nil }
func (v *values) RepeatableString()  {}

func fail(w io.Writer, cmd string, err error) int {
	fmt.Fprintf(w, "%s: %v\n", cmd, err)
	return 1
}
