//go:build linux

package operations

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

type operatorBenchmarkSample struct {
	RunNanoseconds    int64  `json:"run_nanoseconds"`
	ResultNanoseconds int64  `json:"result_nanoseconds"`
	DocumentSHA256    string `json:"document_sha256"`
	InputSHA256       string `json:"input_sha256"`
}

type operatorBenchmarkReport struct {
	SchemaVersion int                       `json:"schema_version"`
	Backend       string                    `json:"backend"`
	ImageID       string                    `json:"image_id"`
	GOARCH        string                    `json:"goarch"`
	GoVersion     string                    `json:"go_version"`
	Samples       []operatorBenchmarkSample `json:"samples"`
}

// Opt-in same-host smoke measurement, not a portable performance SLA.
// Run an identical compiled CLI with each supported foreground profile.
// Initialization/preflight and image provisioning are outside the timer.
func TestPodmanOperatorBenchmark(t *testing.T) {
	backend := os.Getenv("BOOKTOOL_BENCH_BACKEND")
	if backend == "" {
		t.Skip("requires disposable benchmark runtime")
	}
	binary, output := os.Getenv("BOOKTOOL_PODMAN_CLI_BINARY"), os.Getenv("BOOKTOOL_BENCH_OUTPUT")
	image := os.Getenv("BOOKTOOL_BENCH_IMAGE")
	if (backend != "docker" && backend != "podman") || binary == "" || output == "" || image == "" {
		t.Fatal("incomplete benchmark configuration")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	invoke := func(args ...string) ([]byte, error) {
		cmd := exec.CommandContext(ctx, binary, append([]string{"jobs"}, args...)...)
		cmd.Stderr = os.Stderr
		return cmd.Output()
	}
	root, parent := t.TempDir(), t.TempDir()
	entry := "book.adoc"
	if err := os.WriteFile(filepath.Join(root, entry), []byte("= Backend comparison\n\n== Verification\n\nSame reviewed parser.\n"), 0600); err != nil {
		t.Fatal(err)
	}
	binding := []string{"--backend", backend, "--root", root, "--store", filepath.Join(parent, "jobs"),
		"--entry", entry, "--input", entry, "--image-id", image, "--allow", "parse"}
	if backend == "podman" {
		mount := os.Getenv("BOOKTOOL_PODMAN_STORAGE_MOUNT")
		raw, err := invoke("preflight", "--backend", backend, "--runtime-mount", mount, "--image-id", image)
		if err != nil {
			t.Fatal("preflight failed", err)
		}
		profile := filepath.Join(parent, "profile.json")
		if err := os.WriteFile(profile, raw, 0600); err != nil {
			t.Fatal(err)
		}
		binding = append(binding, "--runtime-mount", mount, "--podman-profile", profile)
	}
	args := func(action string, extra ...string) []string {
		return append(append([]string{action}, binding...), extra...)
	}
	raw, err := invoke(args("init")...)
	var info StoreInfo
	if err != nil || json.Unmarshal(raw, &info) != nil || !digestPattern.MatchString(info.InputSHA256) {
		t.Fatal("benchmark init failed", err)
	}
	report := operatorBenchmarkReport{SchemaVersion: 1, Backend: backend, ImageID: image, GOARCH: runtime.GOARCH, GoVersion: runtime.Version()}
	for i := 0; i < 3; i++ {
		key := fmt.Sprintf("backend-benchmark-%04d", i)
		start := time.Now()
		raw, err := invoke(args("run", "--input-sha256", info.InputSHA256, "--key", key)...)
		runNS := time.Since(start).Nanoseconds()
		var out RunOutcome
		if err != nil || json.Unmarshal(raw, &out) != nil || out.Replay || out.Job.State != Succeeded || out.Job.InputSHA256 != info.InputSHA256 {
			t.Fatal("benchmark run failed", string(raw), err)
		}
		if effectiveBackendKind(out.Job.BackendKind) != backend {
			t.Fatal("unexpected backend", out.Job.BackendKind)
		}
		start = time.Now()
		raw, err = invoke(args("result", "--id", out.Job.ID)...)
		resultNS := time.Since(start).Nanoseconds()
		var inspected ParserInspection
		if err != nil || json.Unmarshal(raw, &inspected) != nil || inspected.Status != "current" || inspected.Receipt == nil ||
			!digestPattern.MatchString(inspected.Receipt.DocumentSHA256) || inspected.Receipt.InputSHA256 != info.InputSHA256 {
			t.Fatal("benchmark result failed", err)
		}
		report.Samples = append(report.Samples, operatorBenchmarkSample{
			RunNanoseconds: runNS, ResultNanoseconds: resultNS,
			DocumentSHA256: inspected.Receipt.DocumentSHA256, InputSHA256: info.InputSHA256,
		})
	}
	raw, err = json.MarshalIndent(report, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(output, append(raw, '\n'), 0600); err != nil {
		t.Fatal(err)
	}
	t.Log(string(raw))
}
