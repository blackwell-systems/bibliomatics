package service

import (
	"context"

	"github.com/blackwell-systems/technical-book-toolkit/internal/evidence"
	"github.com/blackwell-systems/technical-book-toolkit/internal/quality"
)

// Readiness summarizes blockers in the recorded quality stages. It cannot
// certify that the plan includes every check or that humans approved release.
type Readiness struct {
	SchemaVersion        int              `json:"schema_version"`
	Evidence             *evidence.Result `json:"evidence,omitempty"`
	Status               string           `json:"status"`
	ReportedChecksClear  bool             `json:"reported_checks_clear"`
	ReleaseApproved      bool             `json:"release_approved"`
	ManualReviewRequired bool             `json:"manual_review_required"`
	Blockers             []quality.Stage  `json:"blockers"`
	Notice               string           `json:"notice"`
}

func (s *Inspection) ReleaseReadiness(ctx context.Context) (Readiness, error) {
	report, err := s.QualitySummary(ctx)
	if err != nil {
		return Readiness{}, err
	}
	r := Readiness{
		SchemaVersion:        1,
		Evidence:             report.Evidence,
		Status:               "unavailable",
		ManualReviewRequired: true,
		Blockers:             []quality.Stage{},
		Notice:               "Recorded quality stages only; no assertion of complete verification scope, legal clearance, editorial approval or release authorization.",
	}
	if report.Evidence != nil {
		r.Status = report.Evidence.Status
	}
	for _, stage := range report.Stages {
		switch stage.Status {
		case "current", "pass", "reported-complete":
		default:
			r.Blockers = append(r.Blockers, stage)
		}
	}
	r.ReportedChecksClear = r.Status == "current" && len(report.Stages) > 0 && len(r.Blockers) == 0
	return r, nil
}
