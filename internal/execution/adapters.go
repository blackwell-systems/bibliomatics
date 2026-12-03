// Package execution constructs and executes trusted, explicitly registered examples.
package execution

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

type Language struct {
	Adapter    string `json:"adapter"`
	Executable string `json:"executable"`
	Version    string `json:"version"`
}

type Example struct {
	ID       string   `json:"id"`
	Sources  []string `json:"sources"`
	CWD      string   `json:"cwd"`
	Language string   `json:"language"`
	Action   string   `json:"action"`
	Args     []string `json:"args"`
	Command  []string `json:"command"`
	Timeout  int      `json:"timeout"`
	Stdout   string   `json:"stdout"`
	Exit     int      `json:"exit"`
}
type Registry map[string]Language

var numericVersion = regexp.MustCompile(`^[0-9]+\.[0-9]+(?:\.[0-9]+)?$`)
var goVersion = regexp.MustCompile(`\bgo([0-9]+\.[0-9]+(?:\.[0-9]+)?)(?:\s|$)`)
var pythonModule = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(?:\.[A-Za-z_][A-Za-z0-9_]*)*$`)
var pythonVersion = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)
var nodeVersion = regexp.MustCompile(`^v([0-9]+\.[0-9]+\.[0-9]+)$`)
var rustVersion = regexp.MustCompile(`^rustc ([0-9]+\.[0-9]+\.[0-9]+)(?:\s|$)`)

func VersionMatches(actual, expected string) bool {
	return numericVersion.MatchString(expected) && (actual == expected || strings.HasPrefix(actual, expected+"."))
}

func NewRegistry(raw map[string]json.RawMessage) (Registry, error) {
	r := make(Registry)
	for name, b := range raw {
		var l Language
		if name == "" || len(b) == 0 || bytes.Equal(bytes.TrimSpace(b), []byte("null")) {
			return nil, fmt.Errorf("invalid language configuration")
		}
		d := json.NewDecoder(bytes.NewReader(b))
		d.DisallowUnknownFields()
		if err := d.Decode(&l); err != nil {
			return nil, fmt.Errorf("language %s: %w", name, err)
		}
		if l.Adapter == "" {
			l.Adapter = name
		}
		switch l.Adapter {
		case "command":
			if l.Executable != "" || l.Version != "" {
				return nil, fmt.Errorf("generic command does not support executable/version configuration")
			}
		case "go", "python", "node", "rust":
		default:
			return nil, fmt.Errorf("unknown adapter: %s", l.Adapter)
		}
		if strings.ContainsRune(l.Executable, 0) || (l.Version != "" && !numericVersion.MatchString(l.Version)) {
			return nil, fmt.Errorf("invalid runtime configuration: %s", name)
		}
		r[name] = l
	}
	return r, nil
}

func argv(a []string, allowEmpty bool) error {
	if len(a) == 0 && !allowEmpty {
		return fmt.Errorf("argv array must be nonempty")
	}
	for _, s := range a {
		if s == "" || strings.ContainsRune(s, 0) {
			return fmt.Errorf("invalid argv argument")
		}
	}
	return nil
}
func (r Registry) Resolve(row Example) (Language, []string, error) {
	l := Language{Adapter: "command"}
	if row.Language != "" {
		var ok bool
		l, ok = r[row.Language]
		if !ok {
			return l, nil, fmt.Errorf("undeclared language: %s", row.Language)
		}
	}
	cmd, err := l.Command(row)
	return l, cmd, err
}

func (l Language) executable(fallback string) string {
	if l.Executable != "" {
		return l.Executable
	}
	return fallback
}

func (l Language) Command(row Example) ([]string, error) {
	if l.Adapter == "command" {
		if row.Action != "" || row.Args != nil {
			return nil, fmt.Errorf("command adapter expects command, not action/args")
		}
		if err := argv(row.Command, false); err != nil {
			return nil, err
		}
		return append([]string(nil), row.Command...), nil
	}
	if row.Command != nil {
		return nil, fmt.Errorf("%s adapter expects action/args, not command", l.Adapter)
	}
	action := row.Action
	if action == "" {
		action = "run"
	}
	if err := argv(row.Args, l.Adapter == "rust"); err != nil {
		return nil, err
	}
	switch l.Adapter {
	case "go":
		if action == "run" || action == "test" {
			return append([]string{l.executable("go"), action}, row.Args...), nil
		}
	case "python":
		if action == "run" && !strings.HasPrefix(row.Args[0], "-") {
			return append([]string{l.executable("python3")}, row.Args...), nil
		}
		if action == "module" && pythonModule.MatchString(row.Args[0]) {
			return append([]string{l.executable("python3"), "-m"}, row.Args...), nil
		}
	case "node":
		if action == "run" && !strings.HasPrefix(row.Args[0], "-") {
			return append([]string{l.executable("node")}, row.Args...), nil
		}
		if action == "test" {
			return append([]string{l.executable("node"), "--test"}, row.Args...), nil
		}
	case "rust":
		if action == "run" || action == "test" || action == "check" {
			return append([]string{l.executable("cargo"), action}, row.Args...), nil
		}
	}
	return nil, fmt.Errorf("unsupported %s action or arguments: %s", l.Adapter, action)
}

func (l Language) VerifyRuntime(ctx context.Context, cwd string) error {
	if l.Version == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var args []string
	var pattern *regexp.Regexp
	switch l.Adapter {
	case "go":
		args = []string{l.executable("go"), "version"}
		pattern = goVersion
	case "python":
		args = []string{l.executable("python3"), "-c", "import sys; print('.'.join(map(str, sys.version_info[:3])))"}
		pattern = pythonVersion
	case "node":
		args = []string{l.executable("node"), "--version"}
		pattern = nodeVersion
	case "rust":
		exe := os.Getenv("RUSTC")
		if exe == "" {
			exe = "rustc"
		}
		args = []string{exe, "--version"}
		pattern = rustVersion
	default:
		return fmt.Errorf("cannot probe %s runtime", l.Adapter)
	}
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Dir = cwd
	cmd.WaitDelay = 2 * time.Second
	var stdout, stderr capped
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if stdout.overflow || stderr.overflow {
		return fmt.Errorf("runtime probe output exceeds 16 MiB limit")
	}
	if err != nil {
		return fmt.Errorf("runtime probe: %w", err)
	}
	text := strings.TrimSpace(stdout.b.String())
	m := pattern.FindStringSubmatch(text)
	if m == nil {
		return fmt.Errorf("unsupported runtime version output: %s", text)
	}
	actual := m[0]
	if len(m) > 1 {
		actual = m[1]
	}
	if !VersionMatches(actual, l.Version) {
		return fmt.Errorf("runtime version mismatch: expected %s, got %s", l.Version, actual)
	}
	return nil
}

type Result struct {
	Stdout []byte
	Stderr []byte
	Exit   int
}

// Run accepts a validated working directory and trusted argv. It never starts
// a shell implicitly. Output is bounded and a cancelled execution cannot pass.
func Run(ctx context.Context, cwd string, args []string, timeout time.Duration) (Result, error) {
	var result Result
	if err := argv(args, false); err != nil {
		return result, err
	}
	if timeout <= 0 || timeout > 600*time.Second {
		return result, fmt.Errorf("timeout must be 1–600 seconds")
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Dir = cwd
	cmd.WaitDelay = 2 * time.Second
	var stdout, stderr capped
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	result.Stdout, result.Stderr = stdout.b.Bytes(), stderr.b.Bytes()
	if ctx.Err() != nil {
		return result, ctx.Err()
	}
	if stdout.overflow || stderr.overflow {
		return result, fmt.Errorf("example output exceeds 16 MiB limit")
	}
	if err != nil {
		if e, ok := err.(*exec.ExitError); ok {
			result.Exit = e.ExitCode()
			if result.Exit < 0 {
				return result, fmt.Errorf("example terminated by signal")
			}
			return result, nil
		}
		return result, err
	}
	return result, nil
}

type capped struct {
	b        bytes.Buffer
	overflow bool
}

func (c *capped) Write(p []byte) (int, error) {
	const max = 16 << 20
	n := len(p)
	left := max - c.b.Len()
	if n > left {
		c.overflow = true
		p = p[:left]
	}
	_, _ = c.b.Write(p)
	return n, nil
}
func EqualOutput(a, b []byte) bool {
	return bytes.Equal(bytes.ReplaceAll(a, []byte("\r\n"), []byte("\n")), bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n")))
}
