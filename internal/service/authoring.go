package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"

	"github.com/blackwell-systems/bibliomatics/internal/authoring"
	"github.com/blackwell-systems/bibliomatics/internal/evidence"
)

// AuthoringService is separately bound by a trusted operator. An ordinary
// Inspection or JobService cannot create proposals through its dispatcher.
// This first service has no write, stage, approval or execution operation.
type AuthoringService struct {
	inspection *Inspection
	binding    *authoring.Binding
}

func BindAuthoring(inspection *Inspection, allowedPaths []string) (*AuthoringService, error) {
	if err := inspection.require(ReadEvidence | ReadContent); err != nil {
		return nil, err
	}
	if inspection.edition == "" {
		return nil, ErrInvalidPage
	}
	id := sha256.Sum256([]byte(string(inspection.root) + "\x00" + inspection.plan))
	b, err := authoring.NewBinding(hex.EncodeToString(id[:]), inspection.edition, allowedPaths)
	if err != nil {
		return nil, err
	}
	return &AuthoringService{inspection: inspection, binding: b}, nil
}

type ProposalPreview struct {
	Proposal *authoring.Proposal
	Evidence evidence.Result
}

// Prepare checks the exact recorded input bytes, never arbitrary unsealed
// workspace files. The current evidence is checked again before returning.
// It assumes a trusted local workspace, not a concurrent hostile writer.
func (s *AuthoringService) Prepare(ctx context.Context, raw []byte) (ProposalPreview, error) {
	if s == nil || s.inspection == nil || s.binding == nil {
		return ProposalPreview{}, ErrCapabilityDenied
	}
	if err := ctx.Err(); err != nil {
		return ProposalPreview{}, err
	}
	req, err := authoring.DecodeRequest(raw)
	if err != nil {
		return ProposalPreview{}, err
	}
	for _, edit := range req.Edits {
		if !s.binding.Allows(edit.Path) {
			return ProposalPreview{}, authoring.ErrDenied
		}
	}
	ctx = evidence.WithReadBudget(ctx, MaxInspectionBytes)
	first, err := s.inspection.EvidenceStatus(ctx)
	if err != nil {
		return ProposalPreview{}, err
	}
	if first.Status != "current" || first.ReceiptSHA256 != req.BaseReceipt {
		return ProposalPreview{}, authoring.ErrStale
	}
	sources := make(map[string][]byte, len(req.Edits))
	remaining := authoring.MaxContentBytes
	for _, edit := range req.Edits {
		if err := ctx.Err(); err != nil {
			return ProposalPreview{}, err
		}
		remaining -= len(edit.Replacement)
		if remaining < 0 {
			return ProposalPreview{}, authoring.ErrLimit
		}
	}
	for _, edit := range req.Edits {
		// Read one byte beyond a zero remaining budget to distinguish an
		// empty regular input from a nonempty input exceeding the budget.
		limit := int64(max(1, min(remaining, authoring.MaxFileBytes)))
		b, err := evidence.ReadVerifiedInput(ctx, s.inspection.root, s.inspection.run, edit.Path, first, limit)
		switch {
		case errors.Is(err, evidence.ErrInputMissing):
			return ProposalPreview{}, authoring.ErrDenied
		case errors.Is(err, evidence.ErrArtifactChanged):
			return ProposalPreview{}, authoring.ErrStale
		case errors.Is(err, evidence.ErrFileLimit):
			return ProposalPreview{}, authoring.ErrLimit
		case err != nil:
			return ProposalPreview{}, err
		}
		remaining -= len(b)
		if remaining < 0 {
			return ProposalPreview{}, authoring.ErrLimit
		}
		sources[edit.Path] = b
	}
	p, err := authoring.Prepare(ctx, s.binding, first.ReceiptSHA256, req, sources)
	if err != nil {
		return ProposalPreview{}, err
	}
	second, err := s.inspection.EvidenceStatus(ctx)
	if err != nil {
		return ProposalPreview{}, err
	}
	if second.Status != "current" || second.ReceiptSHA256 != first.ReceiptSHA256 {
		return ProposalPreview{}, authoring.ErrStale
	}
	if err := ctx.Err(); err != nil {
		return ProposalPreview{}, err
	}
	return ProposalPreview{Proposal: p, Evidence: second}, nil
}
