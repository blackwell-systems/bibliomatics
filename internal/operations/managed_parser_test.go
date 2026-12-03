//go:build linux

package operations

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/blackwell-systems/technical-book-toolkit/internal/workspace"
)

func managedFixture(t *testing.T, image string) (*managedParser, Config) {
	t.Helper()
	root, err := workspace.Open("../../examples/quickstart")
	if err != nil {
		t.Fatal(err)
	}
	p := parserProfile{imageID: image, entry: "book.adoc"}
	names := []string{"book.adoc", "hello.go"}
	limits := SnapshotLimits{Files: 2, FileBytes: 1 << 20, Bytes: 2 << 20}
	binding, reg, err := parserRegistration(root, p, names, limits, "refresh_snapshot")
	if err != nil {
		t.Fatal(err)
	}
	cfg := Config{BindingSHA256: binding, Allowed: Parse, Registrations: []Registration{reg},
		MaxQueued: 2, MaxRunning: 1, MaxRetained: 3}
	s, err := createStore(filepath.Join(t.TempDir(), "jobs"), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	m, err := newManagedParser(s, root, p, names, limits, reg.Operation)
	if err != nil {
		t.Fatal(err)
	}
	return m, cfg
}

func TestManagedParserBinding(t *testing.T) {
	m, _ := managedFixture(t, "sha256:"+digest("a"))
	p := m.profile
	p.imageID = "sha256:" + digest("b")
	if _, err := newManagedParser(m.store, m.root, p, m.names, m.limits, m.operation); !errors.Is(err, ErrDenied) {
		t.Fatal("accepted changed toolchain", err)
	}
	if _, err := newManagedParser(m.store, m.root, m.profile, []string{"book.adoc"}, m.limits, m.operation); !errors.Is(err, ErrDenied) {
		t.Fatal("accepted changed allowlist", err)
	}
	ctx := context.Background()
	input, err := CaptureInputs(ctx, m.root, m.names, m.limits)
	if err != nil {
		t.Fatal(err)
	}
	req := request("0123456789abcdef")
	req.InputSHA256 = input.Digest()
	j, replay, err := m.admit(ctx, req)
	if err != nil || replay || j.State != Queued {
		t.Fatal(j, replay, err)
	}
	j, err = m.store.prepareExecution(j.ID, input.Digest())
	if err != nil || j.ExecutionName != "booktool-job-"+j.ID {
		t.Fatal(j, err)
	}
	j, err = m.store.recordContainer(j.ID, digest("c"))
	if err != nil || j.ContainerID != digest("c") {
		t.Fatal(j, err)
	}
	if _, err := m.store.recordContainer(j.ID, digest("d")); !errors.Is(err, ErrTransition) {
		t.Fatal("container identity overwritten", err)
	}
}

func TestManagedParserIntegration(t *testing.T) {
	image := os.Getenv("BOOKTOOL_ISOLATED_PARSER_IMAGE")
	if image == "" {
		t.Skip("requires the reviewed parser fixture image")
	}
	m, cfg := managedFixture(t, image)
	ctx := context.Background()
	input, err := CaptureInputs(ctx, m.root, m.names, m.limits)
	if err != nil {
		t.Fatal(err)
	}
	req := request("0123456789abcdef")
	req.InputSHA256 = input.Digest()
	j, replay, err := m.admit(ctx, req)
	if err != nil || replay {
		t.Fatal(j, replay, err)
	}
	done, err := m.run(ctx, j.ID)
	if err != nil || done.State != Succeeded || !digestPattern.MatchString(done.ContainerID) {
		t.Fatal(done, err)
	}
	if _, err := os.Stat(filepath.Join(m.store.dir, "work-"+j.ID)); !os.IsNotExist(err) {
		t.Fatal("attempt scratch remained", err)
	}
	if err := m.store.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := openStore(m.store.dir, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	recovered, replay, err := s.Admit(req, "")
	if err != nil || !replay || recovered.ID != j.ID || recovered.ContainerID != done.ContainerID || recovered.State != Succeeded {
		t.Fatal(recovered, replay, err)
	}
	a, err := s.readResult(j.ID)
	if err != nil || validateParserDocument(a.Document, m.profile.entry, m.names) != nil {
		t.Fatal("missing durable real parser artifact", err)
	}
}
