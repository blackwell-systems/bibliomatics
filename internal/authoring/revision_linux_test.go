//go:build linux

package authoring

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestRevisionLedgerConcurrentCAS(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	pub, base := strings.Repeat("a", 64), strings.Repeat("b", 64)
	s, err := OpenRevisionLedger(dir, pub, "light", base)
	if err != nil {
		t.Fatal(err)
	}
	init, err := s.Initialize(ctx)
	if err != nil || init.Replay || init.Head.Record.Generation != 0 {
		t.Fatal(init, err)
	}
	type attempt struct {
		result RevisionCommit
		err    error
	}
	results := make(chan attempt, 16)
	var wg sync.WaitGroup
	for i := 0; i < cap(results); i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			revision, decision := strings.Repeat("c", 64), strings.Repeat("d", 64)
			if i%2 != 0 {
				revision, decision = strings.Repeat("e", 64), strings.Repeat("f", 64)
			}
			other, err := OpenRevisionLedger(dir, pub, "light", base)
			if err != nil {
				results <- attempt{err: err}
				return
			}
			result, err := other.Advance(ctx, init.Head, revision, decision)
			results <- attempt{result: result, err: err}
		}(i)
	}
	wg.Wait()
	close(results)
	var winner RevisionHead
	fresh, replays, conflicts := 0, 0, 0
	for a := range results {
		if errors.Is(a.err, ErrRevisionConflict) {
			conflicts++
			continue
		}
		if a.err != nil {
			t.Fatal(a.err)
		}
		if winner.Digest == "" {
			winner = a.result.Head
		}
		if a.result.Head != winner {
			t.Fatal("competing revisions committed")
		}
		if a.result.Replay {
			replays++
		} else {
			fresh++
		}
	}
	if fresh != 1 || replays != 7 || conflicts != 8 {
		t.Fatal(fresh, replays, conflicts)
	}
	reopened, err := OpenRevisionLedger(dir, pub, "light", base)
	if err != nil {
		t.Fatal(err)
	}
	head, err := reopened.Head(ctx)
	if err != nil || head != winner {
		t.Fatal(head, err)
	}
	next, err := reopened.Advance(ctx, head, strings.Repeat("1", 64), strings.Repeat("2", 64))
	if err != nil || next.Head.Record.Generation != 2 {
		t.Fatal(next, err)
	}
	replay, err := reopened.Advance(ctx, init.Head, winner.Record.Revision, winner.Record.Decision)
	if err != nil || !replay.Replay || replay.Head != winner {
		t.Fatal(replay, err)
	}
	if head, err := reopened.Head(ctx); err != nil || head != next.Head {
		t.Fatal("replay changed head", head, err)
	}
	if _, err := reopened.Advance(ctx, next.Head, base, strings.Repeat("3", 64)); !errors.Is(err, ErrRevisionConflict) {
		t.Fatal("implicit rollback accepted", err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".revision-interrupted"), []byte("incomplete"), 0600); err != nil {
		t.Fatal(err)
	}
	if head, err := reopened.Head(ctx); err != nil || head != next.Head {
		t.Fatal("scratch entry became a revision", head, err)
	}
	if err := os.Remove(filepath.Join(dir, revisionFilename(1))); err != nil {
		t.Fatal(err)
	}
	if _, err := reopened.Head(ctx); !errors.Is(err, ErrRevisionCorrupt) {
		t.Fatal("missing chain record accepted", err)
	}
}

func TestRevisionLedgerRejectsWrongBindingAndCanceledCommit(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	s, err := OpenRevisionLedger(dir, strings.Repeat("a", 64), "light", strings.Repeat("b", 64))
	if err != nil {
		t.Fatal(err)
	}
	init, err := s.Initialize(ctx)
	if err != nil {
		t.Fatal(err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := s.Advance(canceled, init.Head, strings.Repeat("c", 64), strings.Repeat("d", 64)); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if head, err := s.Head(ctx); err != nil || head != init.Head {
		t.Fatal(head, err)
	}
	wrong, err := OpenRevisionLedger(dir, strings.Repeat("a", 64), "dark", strings.Repeat("b", 64))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := wrong.Head(ctx); !errors.Is(err, ErrRevisionCorrupt) {
		t.Fatal("different edition accepted", err)
	}
	if err := os.WriteFile(filepath.Join(dir, revisionFilename(0)), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Head(ctx); !errors.Is(err, ErrRevisionCorrupt) {
		t.Fatal("modified genesis accepted", err)
	}
}
