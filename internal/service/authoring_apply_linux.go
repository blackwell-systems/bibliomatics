//go:build linux

package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"path/filepath"
	"strings"

	"github.com/blackwell-systems/bibliomatics/internal/authoring"
	"github.com/blackwell-systems/bibliomatics/internal/evidence"
)

// RevisionApplication is a separate trusted operator binding for a single
// baseline-to-reviewed-candidate transition. It cannot edit the original
// checkout, execute content, approve release or authorize further revisions.
// All roots are trusted local directories, with no hostile concurrent writers.
type RevisionApplication struct {
	decisions *DecisionStore
	content   *authoring.ContentStore
	ledger    *authoring.RevisionLedger
	baseline  string
}

func BindRevisionApplication(decisions *DecisionStore, contentDir, ledgerDir, baseline string) (*RevisionApplication, error) {
	if decisions == nil || decisions.review == nil || !reviewDigest.MatchString(baseline) ||
		!filepath.IsAbs(contentDir) || !filepath.IsAbs(ledgerDir) {
		return nil, authoring.ErrDenied
	}
	review := decisions.review
	original := review.staging.authoring.inspection
	contentDir, err := filepath.EvalSymlinks(contentDir)
	if err != nil {
		return nil, err
	}
	ledgerDir, err = filepath.EvalSymlinks(ledgerDir)
	if err != nil {
		return nil, err
	}
	if overlaps(contentDir, ledgerDir) {
		return nil, authoring.ErrDenied
	}
	for _, dir := range []string{decisions.dir, review.staging.parent, string(original.root), string(review.verification.root)} {
		if overlaps(contentDir, dir) || overlaps(ledgerDir, dir) {
			return nil, authoring.ErrDenied
		}
	}
	sum := sha256.Sum256([]byte(string(original.root) + "\x00" + original.plan))
	publication := hex.EncodeToString(sum[:])
	content, err := authoring.OpenContentStore(contentDir, publication, original.edition)
	if err != nil {
		return nil, err
	}
	ledger, err := authoring.OpenRevisionLedger(ledgerDir, publication, original.edition, baseline)
	if err != nil {
		return nil, err
	}
	return &RevisionApplication{decisions: decisions, content: content, ledger: ledger, baseline: baseline}, nil
}

func (s *RevisionApplication) checkBaseline(ctx context.Context, m authoring.RevisionManifest) error {
	a := s.decisions.review.staging.authoring.inspection
	current, err := a.EvidenceStatus(ctx)
	if err != nil {
		return err
	}
	sum := sha256.Sum256([]byte(string(a.root) + "\x00" + a.plan))
	if m.Publication != hex.EncodeToString(sum[:]) || m.Edition != a.edition || m.Proposal != "" ||
		current.Status != "current" || current.ReceiptSHA256 != m.BaseReceipt {
		return authoring.ErrStale
	}
	inputs, plan, err := evidence.RecordedInputs(ctx, a.root, a.run, current)
	if err != nil {
		return err
	}
	if plan != m.PlanSHA256 || !maps.Equal(inputs, m.Inputs) {
		return authoring.ErrStale
	}
	return ctx.Err()
}

// Initialize retains the verified baseline before creating genesis. A
// caller must pin the returned genesis record digest for later application.
func (s *RevisionApplication) Initialize(ctx context.Context, stage authoring.Stage) (authoring.RevisionCommit, error) {
	if s == nil || s.content == nil || stage.Digest != s.baseline {
		return authoring.RevisionCommit{}, authoring.ErrDenied
	}
	parent := s.decisions.review.staging.parent
	dir, err := filepath.EvalSymlinks(stage.Directory)
	if err != nil {
		return authoring.RevisionCommit{}, err
	}
	if dir != stage.Directory || filepath.Dir(dir) != parent || !strings.HasPrefix(filepath.Base(dir), "candidate-") {
		return authoring.RevisionCommit{}, authoring.ErrDenied
	}
	ctx = evidence.WithReadBudget(ctx, MaxInspectionBytes)
	m, err := authoring.VerifyBaselineStage(ctx, stage)
	if err != nil {
		return authoring.RevisionCommit{}, err
	}
	if err := s.checkBaseline(ctx, m); err != nil {
		return authoring.RevisionCommit{}, err
	}
	if _, err := s.content.Install(ctx, stage); err != nil {
		return authoring.RevisionCommit{}, err
	}
	retained, err := s.content.Verify(ctx, s.baseline)
	if err != nil {
		return authoring.RevisionCommit{}, err
	}
	if err := s.checkBaseline(ctx, retained); err != nil {
		return authoring.RevisionCommit{}, err
	}
	return s.ledger.Initialize(ctx)
}

// loadAcceptedDecision reads the actual immutable record, not an
// agent-supplied decision body. Expected digest is independently pinned.
func (s *RevisionApplication) loadAcceptedDecision(proposal, digest string) (DraftDecision, error) {
	if !reviewDigest.MatchString(proposal) || !reviewDigest.MatchString(digest) {
		return DraftDecision{}, authoring.ErrInvalid
	}
	raw, err := readDecisionFile(filepath.Join(s.decisions.dir, proposal+".json"))
	if err != nil {
		return DraftDecision{}, err
	}
	sum := sha256.Sum256(raw)
	if hex.EncodeToString(sum[:]) != digest {
		return DraftDecision{}, authoring.ErrStale
	}
	var d DraftDecision
	if err := json.Unmarshal(raw, &d); err != nil {
		return DraftDecision{}, authoring.ErrInvalid
	}
	canonical, err := decisionBytes(d)
	if err != nil || !bytes.Equal(canonical, raw) || d.Review.Proposal != proposal || d.Outcome != "accept_draft" {
		return DraftDecision{}, authoring.ErrDenied
	}
	// The decision may have become visible before a directory sync failed.
	// Confirm durable directory metadata before using it for selection.
	if err := syncDecisionDir(s.decisions.dir); err != nil {
		return DraftDecision{}, err
	}
	return d, nil
}

// Apply changes only the managed revision ledger. The original checkout
// is untouched. Exact review and decision evidence must still be current.
// Only genesis can be advanced in this first integration; no arbitrary
// chaining of proposals based on the original receipt is permitted.
func (s *RevisionApplication) Apply(ctx context.Context, expected authoring.RevisionHead, p *authoring.Proposal, stage authoring.Stage, decisionDigest string) (authoring.RevisionCommit, error) {
	if s == nil || s.ledger == nil || p == nil || expected.Record.Generation != 0 ||
		expected.Record.Revision != s.baseline || !reviewDigest.MatchString(expected.Digest) {
		return authoring.RevisionCommit{}, authoring.ErrDenied
	}
	d, err := s.loadAcceptedDecision(p.Digest(), decisionDigest)
	if err != nil {
		return authoring.RevisionCommit{}, err
	}
	if d.Review.Candidate != stage.Digest {
		return authoring.RevisionCommit{}, authoring.ErrStale
	}
	head, err := s.ledger.Head(ctx)
	if err != nil {
		return authoring.RevisionCommit{}, err
	}
	if head != expected && (head.Record.Generation != 1 || head.Record.ParentRecord != expected.Digest ||
		head.Record.Revision != stage.Digest || head.Record.Decision != decisionDigest) {
		return authoring.RevisionCommit{}, authoring.ErrRevisionConflict
	}
	baseline, err := s.content.Verify(ctx, s.baseline)
	if err != nil {
		return authoring.RevisionCommit{}, err
	}
	ctx = evidence.WithReadBudget(ctx, MaxInspectionBytes)
	if baseline.Proposal != "" || baseline.BaseReceipt != d.Review.BaseReceipt || baseline.PlanSHA256 != d.Review.PlanSHA256 {
		return authoring.RevisionCommit{}, authoring.ErrStale
	}
	if err := s.checkBaseline(ctx, baseline); err != nil {
		return authoring.RevisionCommit{}, err
	}
	actual, err := s.decisions.review.Inspect(ctx, p, stage, d.Review.Verification)
	if err != nil {
		return authoring.RevisionCommit{}, err
	}
	if actual != d.Review {
		return authoring.RevisionCommit{}, authoring.ErrStale
	}
	if _, err := s.content.Install(ctx, stage); err != nil {
		return authoring.RevisionCommit{}, err
	}
	retained, err := s.content.Verify(ctx, stage.Digest)
	if err != nil {
		return authoring.RevisionCommit{}, err
	}
	if retained.Proposal != actual.Proposal || retained.BaseReceipt != actual.BaseReceipt || retained.PlanSHA256 != actual.PlanSHA256 {
		return authoring.RevisionCommit{}, authoring.ErrStale
	}
	if _, err := s.content.Verify(ctx, s.baseline); err != nil {
		return authoring.RevisionCommit{}, err
	}
	// Revalidate both live receipts after content retention, then compare
	// the exact recorded decision. A failed advance leaves only an
	// unselected archive, never an unretained selected revision.
	actual, err = s.decisions.review.Inspect(ctx, p, stage, d.Review.Verification)
	if err != nil {
		return authoring.RevisionCommit{}, err
	}
	again, err := s.loadAcceptedDecision(p.Digest(), decisionDigest)
	if err != nil {
		return authoring.RevisionCommit{}, err
	}
	if actual != d.Review || again != d {
		return authoring.RevisionCommit{}, authoring.ErrStale
	}
	return s.ledger.Advance(ctx, expected, stage.Digest, decisionDigest)
}

// RecordedRevision verifies a pinned selected metadata head and retained
// bytes. It is historical readback, not a current verification assertion.
// No checkout path or executable file is returned.
type RecordedRevision struct {
	Head     authoring.RevisionHead     `json:"head"`
	Manifest authoring.RevisionManifest `json:"manifest"`
	Status   string                     `json:"status"`
}

func (s *RevisionApplication) RecordedHead(ctx context.Context, expectedDigest string) (RecordedRevision, error) {
	if s == nil || s.ledger == nil || !reviewDigest.MatchString(expectedDigest) {
		return RecordedRevision{}, authoring.ErrDenied
	}
	head, err := s.ledger.Head(ctx)
	if err != nil {
		return RecordedRevision{}, err
	}
	if head.Digest != expectedDigest || head.Record.Generation > 1 {
		return RecordedRevision{}, authoring.ErrRevisionConflict
	}
	baseline, err := s.content.Verify(ctx, s.baseline)
	if err != nil {
		return RecordedRevision{}, err
	}
	if baseline.Proposal != "" {
		return RecordedRevision{}, authoring.ErrRevisionCorrupt
	}
	m := baseline
	if head.Record.Generation == 1 {
		m, err = s.content.Verify(ctx, head.Record.Revision)
		if err != nil {
			return RecordedRevision{}, err
		}
		d, err := s.loadAcceptedDecision(m.Proposal, head.Record.Decision)
		if err != nil {
			return RecordedRevision{}, err
		}
		if d.Review.Candidate != head.Record.Revision || d.Review.BaseReceipt != baseline.BaseReceipt ||
			d.Review.Publication != m.Publication || d.Review.Edition != m.Edition ||
			d.Review.PlanSHA256 != m.PlanSHA256 || m.PlanSHA256 != baseline.PlanSHA256 ||
			m.BaseReceipt != baseline.BaseReceipt {
			return RecordedRevision{}, authoring.ErrRevisionCorrupt
		}
	}
	last, err := s.ledger.Head(ctx)
	if err != nil {
		return RecordedRevision{}, err
	}
	if last != head {
		return RecordedRevision{}, authoring.ErrRevisionConflict
	}
	if err := ctx.Err(); err != nil {
		return RecordedRevision{}, err
	}
	return RecordedRevision{Head: head, Manifest: m, Status: "retained_draft_only"}, nil
}
