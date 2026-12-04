//go:build !linux

package service

import (
	"testing"

	"github.com/blackwell-systems/bibliomatics/internal/authoring"
)

func exerciseRevisionApplication(t *testing.T, store *DecisionStore, p *authoring.Proposal, baseline, stage authoring.Stage, decision DecisionResult) {
	t.Helper()
	t.Fatal("Linux revision application fixture called on unsupported host")
}
