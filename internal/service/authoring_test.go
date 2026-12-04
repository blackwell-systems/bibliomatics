package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/blackwell-systems/bibliomatics/internal/authoring"
	"github.com/blackwell-systems/bibliomatics/internal/evidence"
	"github.com/blackwell-systems/bibliomatics/internal/workspace"
)

func TestReceiptBoundAuthoring(t *testing.T) {
	ctx := context.Background()
	root, _ := fixture(t)
	chapter := filepath.Join(string(root), "chapters")
	if err := os.Mkdir(chapter, 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a.adoc", "unrecorded.adoc", "denied.adoc"} {
		if err := os.WriteFile(filepath.Join(chapter, name), []byte("original"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	planPath := filepath.Join(string(root), "plan.json")
	raw, err := os.ReadFile(planPath)
	if err != nil {
		t.Fatal(err)
	}
	var plan evidence.Plan
	if err := json.Unmarshal(raw, &plan); err != nil {
		t.Fatal(err)
	}
	plan.Inputs = append(plan.Inputs, "chapters/a.adoc", "chapters/denied.adoc")
	raw, err = json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(planPath, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if err := evidence.Run(ctx, root, "plan.json", "run", io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	b := Binding{Root: string(root), Plan: "plan.json", Run: "run", Edition: "light", Capabilities: ReadEvidence}
	readOnly, err := Bind(b)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := BindAuthoring(readOnly, []string{"chapters/a.adoc"}); !errors.Is(err, ErrCapabilityDenied) {
		t.Fatal(err)
	}
	b.Capabilities |= ReadContent
	inspection, err := Bind(b)
	if err != nil {
		t.Fatal(err)
	}
	s, err := BindAuthoring(inspection, []string{"chapters/a.adoc", "chapters/unrecorded.adoc"})
	if err != nil {
		t.Fatal(err)
	}
	current, err := inspection.EvidenceStatus(ctx)
	if err != nil || current.Status != "current" {
		t.Fatal(current, err)
	}
	sum := sha256.Sum256([]byte("original"))
	req := authoring.Request{SchemaVersion: 1, BaseReceipt: current.ReceiptSHA256, Edits: []authoring.Edit{{Path: "chapters/a.adoc", BeforeSHA256: hex.EncodeToString(sum[:]), Replacement: "draft"}}}
	prepare := func() (ProposalPreview, error) {
		t.Helper()
		raw, err := json.Marshal(req)
		if err != nil {
			t.Fatal(err)
		}
		return s.Prepare(ctx, raw)
	}
	preview, err := prepare()
	if err != nil || preview.Proposal == nil || preview.Evidence.ReceiptSHA256 != current.ReceiptSHA256 || preview.Proposal.Manifest().Changes[0].After != "draft" {
		t.Fatal(preview, err)
	}
	if actual, err := os.ReadFile(filepath.Join(chapter, "a.adoc")); err != nil || string(actual) != "original" {
		t.Fatal("source mutated", err)
	}
	if runtime.GOOS != "windows" {
		if _, err := BindStaging(s, string(root)); !errors.Is(err, authoring.ErrDenied) {
			t.Fatal("staging inside original accepted", err)
		}
		parent := t.TempDir()
		if err := os.Chmod(parent, 0700); err != nil {
			t.Fatal(err)
		}
		stager, err := BindStaging(s, parent)
		if err != nil {
			t.Fatal(err)
		}
		baseline, err := stager.StageBaseline(ctx, current.ReceiptSHA256)
		if err != nil {
			t.Fatal(err)
		}
		original, err := authoring.VerifyBaselineStage(ctx, baseline)
		if err != nil || original.Proposal != "" || original.Inputs["chapters/a.adoc"] != req.Edits[0].BeforeSHA256 {
			t.Fatal(original, err)
		}
		stage, err := stager.Stage(ctx, preview.Proposal, preview.Proposal.Digest())
		if err != nil {
			t.Fatal(err)
		}
		m, err := authoring.VerifyStage(ctx, stage)
		if err != nil || len(m.Inputs) != 3 || m.BaseReceipt != current.ReceiptSHA256 {
			t.Fatal(m, err)
		}
		if actual, err := os.ReadFile(filepath.Join(stage.Directory, "workspace", "chapters", "a.adoc")); err != nil || string(actual) != "draft" {
			t.Fatal("candidate mismatch", err)
		}
		// A trusted operator prepares an independent verification workspace.
		// The fixture command is the same exact plan, not an agent command.
		verificationRoot, err := workspace.Open(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"book.adoc", "chapters/a.adoc", "chapters/denied.adoc"} {
			bytes, err := os.ReadFile(filepath.Join(stage.Directory, "workspace", filepath.FromSlash(name)))
			if err != nil {
				t.Fatal(err)
			}
			target := filepath.Join(string(verificationRoot), filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(target, bytes, 0600); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(string(verificationRoot), "plan.json"), raw, 0600); err != nil {
			t.Fatal(err)
		}
		if err := evidence.Run(ctx, verificationRoot, "plan.json", "run", io.Discard, io.Discard); err != nil {
			t.Fatal(err)
		}
		v, err := Bind(Binding{Root: string(verificationRoot), Plan: "plan.json", Run: "run", Edition: "light", Capabilities: ReadEvidence})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := BindReview(stager, inspection); !errors.Is(err, authoring.ErrDenied) {
			t.Fatal("original accepted as verification", err)
		}
		review, err := BindReview(stager, v)
		if err != nil {
			t.Fatal(err)
		}
		verified, err := v.EvidenceStatus(ctx)
		if err != nil {
			t.Fatal(err)
		}
		identity, err := review.Inspect(ctx, preview.Proposal, stage, verified.ReceiptSHA256)
		if err != nil || identity.Candidate != stage.Digest || identity.ReleaseApproved || identity.Verification == identity.BaseReceipt {
			t.Fatal(identity, err)
		}
		if runtime.GOOS == "linux" {
			decisionDir := t.TempDir()
			if err := os.Chmod(decisionDir, 0700); err != nil {
				t.Fatal(err)
			}
			store, err := BindDecisions(review, decisionDir)
			if err != nil {
				t.Fatal(err)
			}
			wrong := identity
			wrong.Candidate = current.ReceiptSHA256
			if _, err := store.Record(ctx, preview.Proposal, stage, wrong, "accept_draft"); !errors.Is(err, authoring.ErrStale) {
				t.Fatal("different reviewed identity accepted", err)
			}
			decision, err := store.Record(ctx, preview.Proposal, stage, identity, "accept_draft")
			if err != nil || decision.Replay || decision.Record.Review.ReleaseApproved {
				t.Fatal(decision, err)
			}
			replay, err := store.Record(ctx, preview.Proposal, stage, identity, "accept_draft")
			if err != nil || !replay.Replay || replay.Digest != decision.Digest {
				t.Fatal(replay, err)
			}
			if _, err := store.Record(ctx, preview.Proposal, stage, identity, "reject_draft"); !errors.Is(err, ErrReviewConflict) {
				t.Fatal("decision overwritten", err)
			}
			exerciseRevisionApplication(t, store, preview.Proposal, baseline, stage, decision)
		}
		if _, err := review.Inspect(ctx, preview.Proposal, stage, current.ReceiptSHA256); !errors.Is(err, authoring.ErrStale) {
			t.Fatal("baseline receipt accepted as candidate", err)
		}
		if err := os.WriteFile(filepath.Join(string(verificationRoot), "chapters", "a.adoc"), []byte("different"), 0600); err != nil {
			t.Fatal(err)
		}
		if got, err := review.Inspect(ctx, preview.Proposal, stage, verified.ReceiptSHA256); !errors.Is(err, authoring.ErrStale) || got.Candidate != "" {
			t.Fatal("stale review identity exposed", got, err)
		}
	}
	for _, path := range []string{"chapters/denied.adoc", "chapters/unrecorded.adoc"} {
		req.Edits[0].Path = path
		if p, err := prepare(); !errors.Is(err, authoring.ErrDenied) || p.Proposal != nil {
			t.Fatal(path, p, err)
		}
	}
	req.Edits[0].Path = "chapters/a.adoc"
	if err := os.WriteFile(filepath.Join(chapter, "a.adoc"), []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if p, err := prepare(); !errors.Is(err, authoring.ErrStale) || p.Proposal != nil {
		t.Fatal("stale proposal exposed", p, err)
	}
}
