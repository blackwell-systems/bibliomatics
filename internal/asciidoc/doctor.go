package asciidoc

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

type DoctorCheck struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Detail string `json:"detail"`
	Fix    string `json:"fix,omitempty"`
}

type DoctorReport struct {
	SchemaVersion      int           `json:"schema_version"`
	Passed             bool          `json:"passed"`
	Context            string        `json:"context,omitempty"`
	DockerHostOverride bool          `json:"docker_host_override"`
	ParserImage        string        `json:"parser_image,omitempty"`
	Checks             []DoctorCheck `json:"checks"`
}

func (r *DoctorReport) add(name, status, detail, fix string) {
	r.Checks = append(r.Checks, DoctorCheck{name, status, detail, fix})
	if status == "failed" {
		r.Passed = false
	}
}

// Only helper names are inspected. Never invoke credential helpers or copy
// authentication fields, registry names, endpoints, or raw config into a report.
var helperName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*$`)

func dockerHelpers(path string, lookup func(string) (string, error)) ([]string, error) {
	info, err := os.Stat(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil || !info.Mode().IsRegular() || info.Size() > 1<<20 {
		return nil, fmt.Errorf("Docker config is not a readable bounded regular file")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("cannot read Docker config")
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, (1<<20)+1))
	if err != nil || len(data) > 1<<20 {
		return nil, fmt.Errorf("cannot read bounded Docker config")
	}
	var config struct {
		Store   string            `json:"credsStore"`
		Helpers map[string]string `json:"credHelpers"`
	}
	if err := json.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("invalid Docker config JSON")
	}
	names := map[string]bool{}
	if config.Store != "" {
		names[config.Store] = true
	}
	for _, name := range config.Helpers {
		if name != "" {
			names[name] = true
		}
	}
	var missing []string
	for name := range names {
		if !helperName.MatchString(name) || len(name) > 128 {
			return nil, fmt.Errorf("invalid Docker credential-helper name")
		}
		helper := "docker-credential-" + name
		if _, err := lookup(helper); err != nil {
			missing = append(missing, helper)
		}
	}
	sort.Strings(missing)
	return missing, nil
}

func doctorDocker(ctx context.Context, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "docker", args...)
	cmd.WaitDelay = 2 * time.Second
	stdout := boundedOutput{limit: 64 << 10, cancel: cancel}
	stderr := boundedOutput{limit: 64 << 10, cancel: cancel}
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil || ctx.Err() != nil || stdout.overflow || stderr.overflow {
		return "", fmt.Errorf("Docker command failed or timed out")
	}
	return strings.TrimSpace(stdout.buffer.String()), nil
}

// Doctor is an explicit local diagnostic. Host checks do not pull images or
// modify configuration. With a supplied trusted local image, exercise the
// normal isolated parser using only a disposable synthetic document.
func Doctor(ctx context.Context, image string) DoctorReport {
	r := DoctorReport{SchemaVersion: 1, Passed: true, ParserImage: image,
		DockerHostOverride: os.Getenv("DOCKER_HOST") != "", Checks: []DoctorCheck{}}
	config := os.Getenv("DOCKER_CONFIG")
	if config == "" {
		home, err := os.UserHomeDir()
		if err == nil {
			config = filepath.Join(home, ".docker")
		}
	}
	if config == "" {
		r.add("credential-helpers", "failed", "cannot locate Docker config", "Set DOCKER_CONFIG to the intended configuration directory.")
	} else {
		missing, err := dockerHelpers(filepath.Join(config, "config.json"), exec.LookPath)
		switch {
		case err != nil:
			r.add("credential-helpers", "failed", err.Error(), "Review Docker config JSON and the credential-helper settings.")
		case len(missing) > 0:
			r.add("credential-helpers", "failed", "missing executables: "+strings.Join(missing, ", "), "Install the configured helper or update the stale credsStore/credHelpers settings in the active Docker config.")
		default:
			r.add("credential-helpers", "passed", "configured credential-helper executables are available", "")
		}
	}

	if _, err := exec.LookPath("docker"); err != nil {
		r.add("docker-cli", "failed", "Docker CLI not found", "Install Docker CLI and make it available on PATH.")
		r.add("docker-context", "skipped", "Docker CLI unavailable", "")
		r.add("docker-engine", "skipped", "Docker CLI unavailable", "")
		r.add("parser-image", "skipped", "Docker CLI unavailable", "")
		r.add("parser-scratch", "skipped", "Docker CLI unavailable", "")
		return r
	}
	r.add("docker-cli", "passed", "Docker CLI available", "")
	if name, err := doctorDocker(ctx, "context", "show"); err != nil || name == "" {
		r.add("docker-context", "failed", "cannot determine selected context", "Run docker context ls and select the intended context.")
	} else {
		r.Context = name
		r.add("docker-context", "passed", "selected context recorded; DOCKER_HOST can override it", "")
	}
	if _, err := doctorDocker(ctx, "info", "--format", "{{.ServerVersion}}"); err != nil {
		r.add("docker-engine", "failed", "Docker engine unreachable", "Start the intended Docker engine and check docker context show and any DOCKER_HOST override.")
		r.add("parser-image", "skipped", "Docker engine unavailable", "")
		r.add("parser-scratch", "skipped", "Docker engine unavailable", "")
		return r
	}
	r.add("docker-engine", "passed", "Docker engine reachable", "")
	if image == "" {
		r.add("parser-image", "skipped", "no parser image requested", "")
		r.add("parser-scratch", "skipped", "use --parser-image for an actual mount probe", "")
		return r
	}
	if strings.HasPrefix(image, "-") || strings.TrimSpace(image) != image {
		r.add("parser-image", "failed", "invalid parser image reference", "Supply the name of a trusted local parser image.")
		r.add("parser-scratch", "skipped", "invalid image reference", "")
		return r
	}
	if id, err := doctorDocker(ctx, "image", "inspect", "--format", "{{.Id}}", image); err != nil || id == "" {
		r.add("parser-image", "failed", "parser image unavailable locally", "Build or pull the reviewed parser image explicitly, then repeat doctor.")
		r.add("parser-scratch", "skipped", "parser image unavailable", "")
		return r
	}
	r.add("parser-image", "passed", "requested local parser image exists", "")
	root, err := parserScratch()
	if err != nil {
		r.add("parser-scratch", "failed", "cannot create parser scratch", "Set "+ParserScratchEnv+" to an existing Docker-visible absolute directory.")
		return r
	}
	defer os.RemoveAll(root)
	if err = os.WriteFile(filepath.Join(root, "probe.adoc"), []byte("= Synthetic parser probe\n\nWidgets.\n"), 0600); err != nil {
		r.add("parser-scratch", "failed", "cannot write synthetic probe", "Check permissions and free space in the configured scratch directory.")
		return r
	}
	probeCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	if _, err = Parse(probeCtx, root, "probe.adoc", image, nil); err != nil {
		detail := "synthetic parser probe failed"
		if strings.Contains(err.Error(), "bind source path does not exist") {
			detail = "Docker cannot see the scratch bind source"
		}
		if strings.Contains(err.Error(), "cleanup not confirmed") {
			detail = "parser probe failed; container cleanup not confirmed"
		}
		r.add("parser-scratch", "failed", detail, "Use a Docker-shared absolute "+ParserScratchEnv+" directory and a trusted Ruby/Asciidoctor image; inspect the engine for cleanup failures.")
		return r
	}
	r.add("parser-scratch", "passed", "synthetic document and parser extractor were readable through isolated Docker binds", "")
	return r
}
