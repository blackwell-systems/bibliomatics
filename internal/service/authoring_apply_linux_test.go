//go:build linux

package service

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/blackwell-systems/bibliomatics/internal/authoring"
)

func exerciseRevisionApplication(t *testing.T, store *DecisionStore, p *authoring.Proposal, baseline, stage authoring.Stage, decision DecisionResult) {
	t.Helper()
	ctx := context.Background()
	privateDir := func() string {
		dir := t.TempDir()
		if err := os.Chmod(dir, 0700); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	content, ledger := privateDir(), privateDir()
	if _, err := BindRevisionApplication(store, content, content, baseline.Digest); !errors.Is(err, authoring.ErrDenied) {
		t.Fatal("overlapping stores accepted", err)
	}
	s, err := BindRevisionApplication(store, content, ledger, baseline.Digest)
	if err != nil {
		t.Fatal(err)
	}
	genesis, err := s.Initialize(ctx, baseline)
	if err != nil || genesis.Head.Record.Generation != 0 {
		t.Fatal(genesis, err)
	}
	if _, err := s.Apply(ctx, genesis.Head, p, stage, baseline.Digest); !errors.Is(err, authoring.ErrStale) {
		t.Fatal("unrecorded decision identity accepted", err)
	}
	committed, err := s.Apply(ctx, genesis.Head, p, stage, decision.Digest)
	if err != nil || committed.Replay || committed.Head.Record.Generation != 1 || committed.Head.Record.Revision != stage.Digest {
		t.Fatal(committed, err)
	}
	replay, err := s.Apply(ctx, genesis.Head, p, stage, decision.Digest)
	if err != nil || !replay.Replay || replay.Head != committed.Head {
		t.Fatal(replay, err)
	}
	if _, err := s.Apply(ctx, committed.Head, p, stage, decision.Digest); !errors.Is(err, authoring.ErrDenied) {
		t.Fatal("second generation allowed", err)
	}
	if err := os.RemoveAll(baseline.Directory); err != nil {
		t.Fatal(err)
	}
	reopened, err := BindRevisionApplication(store, content, ledger, baseline.Digest)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := reopened.RecordedHead(ctx, genesis.Head.Digest); !errors.Is(err, authoring.ErrRevisionConflict) {
		t.Fatal("stale head exposed", err)
	}
	// Recovery must depend on retained bytes, not a surviving stage.
	detached := stage.Directory + "-detached"
	if err := os.Rename(stage.Directory, detached); err != nil {
		t.Fatal(err)
	}
	selected, err := reopened.RecordedHead(ctx, committed.Head.Digest)
	if restoreErr := os.Rename(detached, stage.Directory); restoreErr != nil {
		t.Fatal(restoreErr)
	}
	if err != nil || selected.Manifest.Proposal != p.Digest() || selected.Status != "retained_draft_only" {
		t.Fatal(selected, err)
	}
	original := store.review.staging.authoring.inspection.root
	raw, err := os.ReadFile(filepath.Join(string(original), "chapters", "a.adoc"))
	if err != nil || string(raw) != "original" {
		t.Fatal("original changed", err)
	}
	if err := os.Remove(filepath.Join(content, stage.Digest+".rev")); err != nil {
		t.Fatal(err)
	}
	if got, err := reopened.RecordedHead(ctx, committed.Head.Digest); err == nil || got.Head.Digest != "" {
		t.Fatal("missing selected content exposed", got, err)
	}
}
