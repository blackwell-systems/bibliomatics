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

func TestParserReceiptFreshness(t *testing.T) {
	root, err := workspace.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	filename := filepath.Join(string(root), "book.adoc")
	if err := os.WriteFile(filename, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	p := parserProfile{imageID: "sha256:" + digest("a"), entry: "book.adoc"}
	names := []string{"book.adoc"}
	limits := SnapshotLimits{Files: 1, FileBytes: 1024, Bytes: 1024}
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
	defer s.Close()
	m, err := newManagedParser(s, root, p, names, limits, reg.Operation)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	input, err := CaptureInputs(ctx, root, names, limits)
	if err != nil {
		t.Fatal(err)
	}
	req := request("0123456789abcdef")
	req.InputSHA256 = input.Digest()
	j, _, err := m.admit(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	out, err := m.inspectResult(ctx, j.ID)
	if err != nil || out.Status != "unavailable" || out.Receipt != nil || len(out.Document) != 0 {
		t.Fatal(out, err)
	}
	if _, err := s.prepareExecution(j.ID, j.InputSHA256); err != nil {
		t.Fatal(err)
	}
	if _, err := s.recordContainer(j.ID, digest("b")); err != nil {
		t.Fatal(err)
	}
	// Synthetic trusted completion exercises projection only; actual
	// container and parser evidence is tested in TestManagedParserIntegration.
	done, err := s.finishDocument(j.ID, j.InputSHA256, p.entry, names, fixtureParserResult())
	if err != nil {
		t.Fatal(err)
	}
	out, err = m.inspectResult(ctx, j.ID)
	if err != nil || out.Status != "current" || out.Receipt == nil || out.Receipt.Scope != "controlled-parser-only" ||
		out.Receipt.ResultSHA256 != done.EvidenceSHA256 || !digestPattern.MatchString(out.ReceiptSHA256) {
		t.Fatal(out, err)
	}
	if err := os.WriteFile(filename, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	out, err = m.inspectResult(ctx, j.ID)
	if err != nil || out.Status != "stale" || out.Receipt != nil || len(out.Document) != 0 {
		t.Fatal("stale receipt exposed", out, err)
	}
	if err := os.Remove(filename); err != nil {
		t.Fatal(err)
	}
	out, err = m.inspectResult(ctx, j.ID)
	if err != nil || out.Status != "unavailable" || out.Receipt != nil {
		t.Fatal(out, err)
	}
	if err := os.WriteFile(filename, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.dir, resultFilename(j.ID)), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := m.inspectResult(ctx, j.ID); !errors.Is(err, ErrQuarantined) {
		t.Fatal("tampered receipt exposed", err)
	}
}

func TestStoreAttemptLease(t *testing.T) {
	s, _ := runningFixture(t)
	if err := s.holdAttempt(); err != nil {
		t.Fatal(err)
	}
	defer s.releaseAttempt()
	if err := s.holdAttempt(); !errors.Is(err, ErrCapacity) {
		t.Fatal("concurrent attempt admitted", err)
	}
	if err := s.Close(); !errors.Is(err, ErrCapacity) {
		t.Fatal("active attempt lost store ownership", err)
	}
}
