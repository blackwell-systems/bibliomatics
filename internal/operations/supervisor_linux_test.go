//go:build linux

package operations

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestSupervisorLimits(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{"memory.max": "1073741824", "memory.swap.max": "0", "pids.max": "128", "cpu.max": "100000 100000"}
	for name, value := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := verifySupervisorFiles(dir); err != nil {
		t.Fatal(err)
	}
	for name, value := range files {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("max"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := verifySupervisorFiles(dir); !errors.Is(err, ErrBackendUnavailable) {
			t.Fatal("unbounded supervisor accepted", name, err)
		}
		if err := os.WriteFile(p, []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, raw := range []string{"0::/\n", "0::" + supervisorCgroup + "/nested\n", "0::" + supervisorCgroup + "-other\n"} {
		if supervisorMembership([]byte(raw)) {
			t.Fatal("wrong service membership accepted", raw)
		}
	}
	if !supervisorMembership([]byte("0::" + supervisorCgroup + "\n")) {
		t.Fatal("valid service rejected")
	}
}

func TestSupervisorServiceIntegration(t *testing.T) {
	quota := os.Getenv("BOOKTOOL_TEST_SUPERVISOR_QUOTA")
	if quota == "" {
		t.Skip("requires disposable systemd service")
	}
	cfg := config(Parse)
	cfg.Supervisor = true
	dir := filepath.Join(t.TempDir(), "jobs")
	if quota == "200" {
		if s, err := createStore(dir, cfg); !errors.Is(err, ErrBackendUnavailable) {
			if s != nil {
				s.Close()
			}
			t.Fatal("incorrect service quota accepted", err)
		}
		if _, err := os.Lstat(dir); !os.IsNotExist(err) {
			t.Fatal("refused profile created state", err)
		}
		return
	}
	if quota != "100" {
		t.Fatal("unexpected fixture quota")
	}
	if err := verifySupervisor(true); err != nil {
		t.Fatal(err)
	}
	raw, err := exec.Command("/bin/cat", "/proc/self/cgroup").Output()
	if err != nil || !supervisorMembership(raw) {
		t.Fatal("child escaped supervisor envelope", string(raw), err)
	}
	s, err := createStore(dir, cfg)
	if err != nil {
		t.Fatal(err)
	}
	req := request("supervisor-test-0001")
	j, replay, err := s.Admit(req, req.InputSHA256)
	if err != nil || replay {
		s.Close()
		t.Fatal(j, replay, err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := openStore(dir, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	prior, replay, err := reopened.Admit(req, req.InputSHA256)
	if err != nil || !replay || prior.ID != j.ID || prior.State != Interrupted {
		t.Fatal(prior, replay, err)
	}
	if err := reopened.Close(); err != nil {
		t.Fatal(err)
	}
	cfg.Supervisor = false
	if other, err := openStore(dir, cfg); err == nil {
		other.Close()
		t.Fatal("store reopened with reduced authority constraints")
	}
}
