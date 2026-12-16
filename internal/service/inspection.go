// Package service exposes operator-configured application operations for
// the CLI and future read-only adapters. It does not execute or write.
package service

import (
	"context"
	"fmt"
	"path"
	"strings"

	"github.com/blackwell-systems/bibliomatics/internal/evidence"
	"github.com/blackwell-systems/bibliomatics/internal/knowledge"
	"github.com/blackwell-systems/bibliomatics/internal/quality"
	"github.com/blackwell-systems/bibliomatics/internal/workspace"
)

// MaxInspectionBytes is the aggregate evidence-reader allowance per request.
// Rechecks consume the same allowance; exhaustion returns an error.
const MaxInspectionBytes = 1 << 30

// Inspection is bound to a trusted workspace and one declared evidence run.
// The plan supplies the edition. Callers cannot select paths per request.
type Inspection struct {
	root     workspace.Root
	plan     string
	run      string
	edition  string
	allowed  Capability
	capacity knowledge.Capacity
}

// WithLargeKnowledge returns a separate operator binding. Query parameters
// cannot increase capacity or change the capability allowlist.
func (s Inspection) WithLargeKnowledge() *Inspection {
	s.capacity = knowledge.LargeCapacity()
	return &s
}

// Binding fixes the workspace, plan, run, expected edition and capabilities.
// Only a trusted local operator may construct a binding.
type Binding struct {
	Root         string
	Plan         string
	Run          string
	Edition      string
	Capabilities Capability
}

// Bind is the explicit operator-facing constructor for future adapters.
func Bind(b Binding) (*Inspection, error) {
	if b.Root == "" || b.Edition == "" || strings.TrimSpace(b.Edition) != b.Edition || len(b.Edition) > 256 || strings.ContainsAny(b.Edition, "\r\n\x00") {
		return nil, ErrInvalidPage
	}
	root, err := workspace.Open(b.Root)
	if err != nil {
		return nil, err
	}
	s, err := NewInspectionWithCapabilities(root, b.Plan, b.Run, b.Capabilities)
	if err != nil {
		return nil, err
	}
	s.edition = b.Edition
	return s, nil
}

func (s *Inspection) checkEdition(r evidence.Result) error {
	if s.edition != "" && r.Edition != "" && r.Edition != s.edition {
		return ErrEditionMismatch
	}
	return nil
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
		return nil, fmt.Errorf("%w: workspace required", ErrInvalidPage)
	}
	for _, name := range []string{plan, run} {
		if name == "" || name == "." || name == ".." || strings.HasPrefix(name, "../") || path.IsAbs(name) || path.Clean(name) != name || strings.ContainsAny(name, "\\\x00:") {
			return nil, fmt.Errorf("%w: noncanonical inspection path", ErrInvalidPage)
		}
		if _, err := root.Resolve("", name); err != nil {
			return nil, err
		}
	}
	return &Inspection{root: root, plan: plan, run: run, allowed: allowed, capacity: knowledge.DefaultCapacity()}, nil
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
	if err := s.checkEdition(r); err != nil {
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
	r, err := quality.SummarizeBoundContext(evidence.WithReadBudget(ctx, MaxInspectionBytes), s.root, s.plan, s.run)
	if err != nil {
		return quality.Report{}, err
	}
	if r.Evidence != nil {
		if err := s.checkEdition(*r.Evidence); err != nil {
			return quality.Report{}, err
		}
	}
	return r, nil
}
