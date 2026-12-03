//go:build linux

package operations

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/blackwell-systems/technical-book-toolkit/internal/workspace"
)

func TestHostEnvelopeLimits(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{"memory.max": "536870912", "memory.swap.max": "0", "pids.max": "128", "cpu.max": "200000 100000"}
	for name, value := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := verifySliceFiles(dir); err != nil {
		t.Fatal(err)
	}
	for name, value := range files {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("max"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := verifySliceFiles(dir); !errors.Is(err, ErrBackendUnavailable) {
			t.Fatal("unbounded controller accepted", name, err)
		}
		if err := os.WriteFile(path, []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAggregateHostEnvelope(t *testing.T) {
	if os.Getenv("BOOKTOOL_TEST_HOST_ENVELOPE") != "1" {
		t.Skip("requires a dedicated provisioned cgroup v2 slice")
	}
	testAggregateHostEnvelope(t, "")
}

func TestCombinedEnvelopeOverlap(t *testing.T) {
	mount := os.Getenv("BOOKTOOL_TEST_COMBINED_ENVELOPE")
	if mount == "" {
		t.Skip("requires disposable combined resource envelopes")
	}
	testAggregateHostEnvelope(t, mount)
}

func testAggregateHostEnvelope(t *testing.T, mount string) {
	image := os.Getenv("BOOKTOOL_ISOLATION_PROBE_IMAGE")
	if image == "" {
		t.Fatal("missing probe image")
	}
	root, err := workspace.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(string(root), "cancel.adoc"), []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	p, names, limits, cfg, err := parallelRecoveryConfig(root, image)
	if err != nil {
		t.Fatal(err)
	}
	p.hostEnvelope = true
	_, reg, err := parserRegistration(root, p, names, limits, cfg.Registrations[0].Operation)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Registrations[0] = reg
	var storeDir string
	if mount == "" {
		storeDir = filepath.Join(t.TempDir(), "jobs")
	} else {
		obs, err := inspectStorageEnvelope(mount)
		if err != nil {
			t.Fatal(err)
		}
		cfg.Storage = &obs.storageEnvelope
		cfg.StorageNodes = storageInputNodes(names)
		cfg.Supervisor = true
		storeDir = filepath.Join(mount, "jobs-combined-overlap")
		defer os.RemoveAll(storeDir)
	}
	s, err := createStore(storeDir, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	m, err := newManagedParserWithSlots(s, root, p, names, limits, reg.Operation, 2)
	if err != nil {
		t.Fatal(err)
	}
	live := startLiveOperator(&OperatorSession{manager: m})
	defer live.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	input, err := CaptureInputs(ctx, root, names, limits)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, key := range []string{"host-envelope-0001", "host-envelope-0002"} {
		req := request(key)
		req.InputSHA256 = input.Digest()
		a, err := live.Submit(ctx, req)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, a.Job.ID)
		waitLiveRunningContainer(t, live, a.Job.ID)
	}
	dir := filepath.Join("/sys/fs/cgroup", parserSlice)
	if err := verifySliceFiles(dir); err != nil {
		t.Fatal(err)
	}
	for _, id := range ids {
		j, err := live.Status(id)
		if err != nil || j.State != Running {
			t.Fatal(j, err)
		}
		raw, err := exec.CommandContext(ctx, "/usr/bin/docker", "--host", "unix:///var/run/docker.sock", "container", "inspect", "--format", "{{.State.Pid}}", j.ContainerID).Output()
		if err != nil {
			t.Fatal(err)
		}
		pid := strings.TrimSpace(string(raw))
		cgroup, err := os.ReadFile(filepath.Join("/proc", pid, "cgroup"))
		if err != nil || strings.TrimSpace(string(cgroup)) != "0::/"+parserSlice+"/docker-"+j.ContainerID+".scope" {
			t.Fatal("running worker is not beneath aggregate kernel budget", string(cgroup), err)
		}
	}
	if mount != "" {
		if err := verifySupervisor(true); err != nil {
			t.Fatal(err)
		}
		for _, id := range ids {
			stage := filepath.Join(storeDir, "work-"+id)
			if err := verifyStoreStorage(storeDir, cfg.Storage, false); err != nil {
				t.Fatal(err)
			}
			if st, err := os.Stat(stage); err != nil || !st.IsDir() {
				t.Fatal("missing live scratch on dedicated mount", stage, err)
			}
		}
	}
	if err := live.Close(); err != nil {
		t.Fatal(err)
	}
	if err := verifySliceFiles(dir); err != nil {
		t.Fatal(err)
	}
	if mount != "" {
		reopened, err := openStore(storeDir, cfg)
		if err != nil {
			t.Fatal(err)
		}
		defer reopened.Close()
		for _, id := range ids {
			j, err := reopened.Status(id)
			if err != nil || j.State != Canceled || j.Reservation != nil {
				t.Fatal("combined cleanup not durable", j, err)
			}
			if _, err := os.Stat(filepath.Join(storeDir, "work-"+id)); !os.IsNotExist(err) {
				t.Fatal("combined scratch remained", err)
			}
		}
	}
}
