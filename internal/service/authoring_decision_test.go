package service

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

func TestDecisionCommitRace(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux decision storage contract")
	}
	ctx := context.Background()
	dir := t.TempDir()
	record := DraftDecision{SchemaVersion: 1, Authority: "trusted_local_operator", Outcome: "accept_draft",
		Review: ReviewIdentity{SchemaVersion: 1, Publication: strings.Repeat("a", 64), Edition: "light",
			BaseReceipt: strings.Repeat("b", 64), Proposal: strings.Repeat("c", 64),
			Candidate: strings.Repeat("d", 64), Verification: strings.Repeat("e", 64), PlanSHA256: strings.Repeat("f", 64)}}
	rejected := record
	rejected.Outcome = "reject_draft"
	type attempt struct {
		result DecisionResult
		err    error
	}
	results := make(chan attempt, 16)
	var wg sync.WaitGroup
	for i := 0; i < cap(results); i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			r := record
			if i%2 != 0 {
				r = rejected
			}
			result, err := commitDecision(ctx, dir, r)
			results <- attempt{result: result, err: err}
		}(i)
	}
	wg.Wait()
	close(results)
	var winner DraftDecision
	fresh, replays, conflicts := 0, 0, 0
	for a := range results {
		if errors.Is(a.err, ErrReviewConflict) {
			conflicts++
			continue
		}
		if a.err != nil {
			t.Fatal(a.err)
		}
		if winner.SchemaVersion == 0 {
			winner = a.result.Record
		}
		if a.result.Record != winner {
			t.Fatal("competing decisions succeeded")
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
	got, err := commitDecision(ctx, dir, winner)
	if err != nil || !got.Replay {
		t.Fatal(got, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 || entries[0].Name() != record.Review.Proposal+".json" {
		t.Fatal(entries, err)
	}
	if err := os.WriteFile(filepath.Join(dir, entries[0].Name()), []byte("tampered"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := commitDecision(ctx, dir, winner); !errors.Is(err, ErrReviewConflict) {
		t.Fatal("tampered record overwritten", err)
	}
}
