package service

import (
	"context"
	"encoding/json"
	"maps"
	"path/filepath"
	"strings"

	"github.com/blackwell-systems/bibliomatics/internal/authoring"
	"github.com/blackwell-systems/bibliomatics/internal/evidence"
)

// ReviewService binds one proposal service, its private stage, and a
// separately prepared operator verification run. It never runs commands,
// creates approval, or grants application authority.
type ReviewService struct {
	staging      *StagingService
	verification *Inspection
}

func overlaps(a, b string) bool {
	inside := func(parent, child string) bool {
		rel, err := filepath.Rel(parent, child)
		return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
	}
	return inside(a, b) || inside(b, a)
}

func BindReview(staging *StagingService, verification *Inspection) (*ReviewService, error) {
	if staging == nil || staging.authoring == nil || verification == nil {
		return nil, ErrCapabilityDenied
	}
	if err := verification.require(ReadEvidence); err != nil {
		return nil, err
	}
	original := staging.authoring.inspection
	if verification.edition == "" || verification.edition != original.edition ||
		overlaps(string(original.root), string(verification.root)) ||
		overlaps(staging.parent, string(verification.root)) {
		return nil, authoring.ErrDenied
	}
	return &ReviewService{staging: staging, verification: verification}, nil
}

// ReviewIdentity is a copyable descriptive identity, not an authorization
// token. It must be recomputed against the bound live evidence before use.
type ReviewIdentity struct {
	SchemaVersion   int    `json:"schema_version"`
	Publication     string `json:"publication"`
	Edition         string `json:"edition"`
	BaseReceipt     string `json:"base_receipt_sha256"`
	Proposal        string `json:"proposal_sha256"`
	Candidate       string `json:"candidate_sha256"`
	Verification    string `json:"verification_receipt_sha256"`
	PlanSHA256      string `json:"plan_sha256"`
	ReleaseApproved bool   `json:"release_approved"`
}

func (s *ReviewService) Inspect(ctx context.Context, p *authoring.Proposal, stage authoring.Stage, expectedVerification string) (ReviewIdentity, error) {
	if s == nil || s.staging == nil || p == nil || len(expectedVerification) != 64 {
		return ReviewIdentity{}, authoring.ErrDenied
	}
	// Only a direct scratch child of the bound stage directory is accepted.
	dir, err := filepath.EvalSymlinks(stage.Directory)
	if err != nil {
		return ReviewIdentity{}, err
	}
	if dir != stage.Directory || filepath.Dir(dir) != s.staging.parent ||
		!strings.HasPrefix(filepath.Base(dir), "candidate-") {
		return ReviewIdentity{}, authoring.ErrDenied
	}
	ctx = evidence.WithReadBudget(ctx, MaxInspectionBytes)
	a := s.staging.authoring
	first, err := a.inspection.EvidenceStatus(ctx)
	if err != nil {
		return ReviewIdentity{}, err
	}
	pm := p.Manifest()
	if first.Status != "current" || first.ReceiptSHA256 != pm.BaseReceipt {
		return ReviewIdentity{}, authoring.ErrStale
	}
	// Rebuild the proposal from authorized, receipt-bound inputs, rather
	// than trusting a proposal object from another binding.
	req := authoring.Request{SchemaVersion: 1, BaseReceipt: pm.BaseReceipt, Edits: []authoring.Edit{}}
	for _, c := range pm.Changes {
		req.Edits = append(req.Edits, authoring.Edit{Path: c.Path, BeforeSHA256: c.BeforeSHA256, Replacement: c.After})
	}
	raw, err := json.Marshal(req)
	if err != nil {
		return ReviewIdentity{}, err
	}
	preview, err := a.Prepare(ctx, raw)
	if err != nil {
		return ReviewIdentity{}, err
	}
	if preview.Proposal.Digest() != p.Digest() {
		return ReviewIdentity{}, authoring.ErrDenied
	}
	m, err := authoring.VerifyStage(ctx, stage)
	if err != nil {
		return ReviewIdentity{}, err
	}
	inputs, plan, err := evidence.RecordedInputs(ctx, a.inspection.root, a.inspection.run, first)
	if err != nil {
		return ReviewIdentity{}, err
	}
	for _, c := range pm.Changes {
		if inputs[c.Path] != c.BeforeSHA256 {
			return ReviewIdentity{}, authoring.ErrStale
		}
		inputs[c.Path] = c.AfterSHA256
	}
	if m.Publication != pm.Publication || m.Edition != pm.Edition || m.BaseReceipt != pm.BaseReceipt ||
		m.Proposal != p.Digest() || m.PlanSHA256 != plan || !maps.Equal(m.Inputs, inputs) {
		return ReviewIdentity{}, authoring.ErrStale
	}
	v, err := s.verification.EvidenceStatus(ctx)
	if err != nil {
		return ReviewIdentity{}, err
	}
	if v.Status != "current" || v.ReceiptSHA256 != expectedVerification || v.ReceiptSHA256 == first.ReceiptSHA256 {
		return ReviewIdentity{}, authoring.ErrStale
	}
	verifiedInputs, verifiedPlan, err := evidence.RecordedInputs(ctx, s.verification.root, s.verification.run, v)
	if err != nil {
		return ReviewIdentity{}, err
	}
	if verifiedPlan != plan || !maps.Equal(verifiedInputs, m.Inputs) {
		return ReviewIdentity{}, authoring.ErrStale
	}
	// Recheck every mutable binding before exposing the identity.
	if _, err := authoring.VerifyStage(ctx, stage); err != nil {
		return ReviewIdentity{}, err
	}
	for _, pair := range []struct {
		inspection *Inspection
		receipt    string
	}{{a.inspection, first.ReceiptSHA256}, {s.verification, v.ReceiptSHA256}} {
		current, err := pair.inspection.EvidenceStatus(ctx)
		if err != nil {
			return ReviewIdentity{}, err
		}
		if current.Status != "current" || current.ReceiptSHA256 != pair.receipt {
			return ReviewIdentity{}, authoring.ErrStale
		}
	}
	if err := ctx.Err(); err != nil {
		return ReviewIdentity{}, err
	}
	return ReviewIdentity{SchemaVersion: 1, Publication: m.Publication, Edition: m.Edition,
		BaseReceipt: m.BaseReceipt, Proposal: m.Proposal, Candidate: stage.Digest,
		Verification: v.ReceiptSHA256, PlanSHA256: plan}, nil
}
