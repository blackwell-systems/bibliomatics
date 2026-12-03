// Package service exposes operator-configured application operations for
// the CLI and future read-only adapters. It does not execute or write.
package service

import (
	"context"
	"fmt"
	"path"
	"strings"

	"github.com/blackwell-systems/technical-book-toolkit/internal/evidence"
	"github.com/blackwell-systems/technical-book-toolkit/internal/quality"
	"github.com/blackwell-systems/technical-book-toolkit/internal/workspace"
)

// MaxInspectionBytes is the aggregate evidence-reader allowance per request.
// Rechecks consume the same allowance; exhaustion returns an error.
const MaxInspectionBytes = 1 << 30

// Inspection is bound to a trusted workspace and one declared evidence run.
// The plan supplies the edition. Callers cannot select paths per request.
type Inspection struct {
	root    workspace.Root
	plan    string
	run     string
	allowed Capability
}

// NewInspection is for trusted operator configuration, not protocol requests.
func NewInspection(root workspace.Root, plan, run string) (*Inspection, error) {
	return NewInspectionWithCapabilities(root, plan, run, AllReadCapabilities)
}

// NewInspectionWithCapabilities permits only the explicitly selected reads.
// A zero allowlist denies every operation. Only trusted operators call it.
func NewInspectionWithCapabilities(root workspace.Root, plan, run string, allowed Capability) (*Inspection, error) {
	if err := validateCapabilities(allowed); err != nil {
		return nil, err
	}
	if root == "" {
		return nil, fmt.Errorf("workspace required")
	}
	for _, name := range []string{plan, run} {
		if name == "" || name == "." || name == ".." || strings.HasPrefix(name, "../") || path.IsAbs(name) || path.Clean(name) != name {
			return nil, fmt.Errorf("invalid inspection path %q", name)
		}
		if _, err := root.Resolve("", name); err != nil {
			return nil, err
		}
	}
	return &Inspection{root: root, plan: plan, run: run, allowed: allowed}, nil
}

// EvidenceStatus checks the declared plan, inputs and sealed artifacts.
// Non-current evidence is a result, not an infrastructure error.
func (s *Inspection) EvidenceStatus(ctx context.Context) (evidence.Result, error) {
	if err := s.require(ReadEvidence); err != nil {
		return evidence.Result{}, err
	}
	r, err := evidence.VerifyContext(evidence.WithReadBudget(ctx, MaxInspectionBytes), s.root, s.plan, s.run)
	if err != nil {
		return evidence.Result{}, err
	}
	return evidence.BoundFindings(r), nil
}

// QualitySummary returns only evidence-bound report semantics and never
// grants approval. Non-current receipts suppress individual stage results.
func (s *Inspection) QualitySummary(ctx context.Context) (quality.Report, error) {
	if err := s.require(ReadQuality); err != nil {
		return quality.Report{}, err
	}
	return quality.SummarizeBoundContext(evidence.WithReadBudget(ctx, MaxInspectionBytes), s.root, s.plan, s.run)
}
