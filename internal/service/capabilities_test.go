package service

import (
	"context"
	"errors"
	"testing"
)

func TestInspectionCapabilities(t *testing.T) {
	root, _ := fixture(t)
	ctx := context.Background()
	if _, err := NewInspectionWithCapabilities(root, "plan.json", "run", ReadSections); err == nil {
		t.Fatal("accepted capability without evidence prerequisite")
	}
	if _, err := NewInspectionWithCapabilities(root, "plan.json", "run", Capability(1<<31)); err == nil {
		t.Fatal("accepted unknown capability")
	}
	denied, err := NewInspectionWithCapabilities(root, "plan.json", "run", 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := denied.EvidenceStatus(ctx); !errors.Is(err, ErrCapabilityDenied) {
		t.Fatal(err)
	}
	s, err := NewInspectionWithCapabilities(root, "plan.json", "run", ReadEvidence|ReadSections)
	if err != nil {
		t.Fatal(err)
	}
	if r, err := s.EvidenceStatus(ctx); err != nil || r.Status != "incomplete" {
		t.Fatal(r, err)
	}
	if r, err := s.ListSections(ctx, SectionRequest{}); err != nil || r.Status != "incomplete" {
		t.Fatal(r, err)
	}
	if _, err := s.QualitySummary(ctx); !errors.Is(err, ErrCapabilityDenied) {
		t.Fatal(err)
	}
	if _, err := s.Diagnostics(ctx, ReportRequest{}); !errors.Is(err, ErrCapabilityDenied) {
		t.Fatal(err)
	}
	if _, err := s.Concepts(ctx, ReportRequest{}); !errors.Is(err, ErrCapabilityDenied) {
		t.Fatal(err)
	}
	if _, err := s.APICoverage(ctx, ReportRequest{}); !errors.Is(err, ErrCapabilityDenied) {
		t.Fatal(err)
	}
}
