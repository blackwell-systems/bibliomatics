//go:build linux

package operations

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPodmanCompiledOperatorCLI(t *testing.T) {
	binary := os.Getenv("BOOKTOOL_PODMAN_CLI_BINARY")
	if os.Getenv("BOOKTOOL_PODMAN_CLI_ENVELOPE") != "1" || binary == "" {
		t.Skip("requires compiled CLI inside disposable owner service")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Second)
	defer cancel()
	invoke := func(args ...string) ([]byte, error) {
		cmd := exec.CommandContext(ctx, binary, append([]string{"jobs"}, args...)...)
		cmd.Stderr = os.Stderr
		return cmd.Output()
	}
	mount := os.Getenv("BOOKTOOL_PODMAN_STORAGE_MOUNT")
	for _, crash := range []bool{false, true} {
		name, entry, image := "success", "book.adoc", os.Getenv("BOOKTOOL_PODMAN_PARSER_IMAGE")
		if crash {
			name, entry, image = "crash", "cancel.adoc", os.Getenv("BOOKTOOL_PODMAN_PROBE_IMAGE")
		}
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.WriteFile(filepath.Join(root, entry), []byte("= Compiled CLI\n\nVerified.\n"), 0600); err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			store, profile := filepath.Join(dir, "jobs"), filepath.Join(dir, "profile.json")
			raw, err := invoke("preflight", "--backend", "podman", "--runtime-mount", mount, "--image-id", image)
			var report PodmanPreflightReport
			if err != nil || json.Unmarshal(raw, &report) != nil || !report.valid(image) {
				t.Fatal("compiled preflight failed", string(raw), err)
			}
			if err := os.WriteFile(profile, raw, 0600); err != nil {
				t.Fatal(err)
			}
			binding := []string{"--backend", "podman", "--runtime-mount", mount, "--podman-profile", profile,
				"--root", root, "--store", store, "--entry", entry, "--input", entry, "--image-id", image, "--allow", "parse"}
			args := func(action string, extra ...string) []string {
				return append(append([]string{action}, binding...), extra...)
			}
			raw, err = invoke(args("init")...)
			var info StoreInfo
			if err != nil || json.Unmarshal(raw, &info) != nil || !digestPattern.MatchString(info.InputSHA256) {
				t.Fatal("compiled init failed", string(raw), err)
			}
			run := args("run", "--input-sha256", info.InputSHA256, "--key", "podman-cli-fixture-0001")
			if !crash {
				raw, err = invoke(run...)
				var out RunOutcome
				if err != nil || json.Unmarshal(raw, &out) != nil || out.Replay || out.Job.State != Succeeded || out.Job.BackendKind != "podman" {
					t.Fatal("compiled run failed", string(raw), err)
				}
				raw, err = invoke(args("result", "--id", out.Job.ID)...)
				var receipt ParserInspection
				if err != nil || json.Unmarshal(raw, &receipt) != nil || !digestPattern.MatchString(receipt.ReceiptSHA256) {
					t.Fatal("compiled result failed", err)
				}
				raw, err = invoke(run...)
				var replay RunOutcome
				if err != nil || json.Unmarshal(raw, &replay) != nil || !replay.Replay || replay.Job.ID != out.Job.ID {
					t.Fatal("compiled replay changed", err)
				}
				raw, err = invoke(args("result", "--id", out.Job.ID)...)
				var again ParserInspection
				if err != nil || json.Unmarshal(raw, &again) != nil || again.ReceiptSHA256 != receipt.ReceiptSHA256 {
					t.Fatal("compiled receipt changed", err)
				}
				return
			}
			cmd := exec.CommandContext(ctx, binary, append([]string{"jobs"}, run...)...)
			cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			defer func() {
				_ = cmd.Process.Kill()
				_ = cmd.Wait()
			}()
			b := podmanParserExperiment{
				scope:      podmanScope{Home: filepath.Join(mount, "home"), GraphRoot: filepath.Join(mount, "graph"), RunRoot: filepath.Join(mount, "run")},
				executable: report.ExecutableSHA256,
				identity:   report.RuntimeScopeSHA256,
			}
			deadline, stop := context.WithTimeout(ctx, 30*time.Second)
			defer stop()
			var job Job
			for deadline.Err() == nil {
				state, err := readStateFile(filepath.Join(store, "state.json"))
				if err == nil && len(state.Jobs) == 1 {
					j := state.Jobs[0].Job
					if j.State == Running && j.Reservation != nil && j.BackendKind == "podman" && digestPattern.MatchString(j.ContainerID) {
						current, err := b.command(deadline, controlLimit, "ps", "--no-trunc", "--filter", "status=running", "--format", "{{.ID}}")
						if err == nil && strings.TrimSpace(string(current)) == j.ContainerID {
							job = j
							break
						}
					}
				}
				time.Sleep(100 * time.Millisecond)
			}
			if job.ID == "" {
				t.Fatal("compiled running job not observed")
			}
			if err := cmd.Process.Kill(); err != nil {
				t.Fatal(err)
			}
			if err := cmd.Wait(); err == nil {
				t.Fatal("CLI did not die abruptly")
			}
			raw, err = invoke(args("list")...)
			var list JobList
			if err != nil || json.Unmarshal(raw, &list) != nil || !list.Quarantined || len(list.Jobs) != 1 ||
				list.Jobs[0].State != Interrupted || list.Jobs[0].Reservation == nil || list.Jobs[0].ContainerID != job.ContainerID {
				t.Fatal("compiled reopen failed", string(raw), err)
			}
			raw, err = invoke(args("reconcile", "--id", job.ID)...)
			var recovered Job
			if err != nil || json.Unmarshal(raw, &recovered) != nil || recovered.Recovery == nil ||
				!recovered.Recovery.Absent || recovered.Reservation == nil || recovered.State != Interrupted {
				t.Fatal("compiled recovery failed", string(raw), err)
			}
			if current, err := b.list(ctx); err != nil || current != "" {
				t.Fatal("container remained", current, err)
			}
			if _, err := os.Stat(filepath.Join(store, "work-"+job.ID)); err != nil {
				t.Fatal("interrupted scratch lost", err)
			}
			if _, err := invoke(args("run", "--input-sha256", info.InputSHA256, "--key", "podman-cli-fixture-0002")...); err == nil {
				t.Fatal("new execution escaped quarantine")
			}
			raw, err = invoke(args("list")...)
			if err != nil || json.Unmarshal(raw, &list) != nil || !list.Quarantined || len(list.Jobs) != 1 ||
				list.Jobs[0].Recovery == nil || list.Jobs[0].Recovery.Revision != recovered.Recovery.Revision {
				t.Fatal("recovery did not persist", string(raw), err)
			}
		})
	}
}
