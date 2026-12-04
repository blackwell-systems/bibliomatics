package service

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/blackwell-systems/bibliomatics/internal/authoring"
	"github.com/blackwell-systems/bibliomatics/internal/evidence"
)

// StagingService is a separate operator binding, never an inspection or
// proposal request option. It writes only new private scratch directories.
type StagingService struct {
	authoring *AuthoringService
	parent    string
}

func BindStaging(s *AuthoringService, parent string) (*StagingService, error) {
	if runtime.GOOS == "windows" || s == nil || s.binding == nil || !filepath.IsAbs(parent) {
		return nil, ErrCapabilityDenied
	}
	p, err := filepath.EvalSymlinks(parent)
	if err != nil {
		return nil, err
	}
	rel, err := filepath.Rel(string(s.inspection.root), p)
	if err != nil || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))) {
		return nil, authoring.ErrDenied
	}
	info, err := os.Stat(p)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return nil, authoring.ErrDenied
	}
	return &StagingService{authoring: s, parent: p}, nil
}

func (s *StagingService) Stage(ctx context.Context, p *authoring.Proposal, digest string) (authoring.Stage, error) {
	if s == nil || s.authoring == nil || p == nil || p.Digest() != digest {
		return authoring.Stage{}, authoring.ErrDenied
	}
	a := s.authoring
	ctx = evidence.WithReadBudget(ctx, MaxInspectionBytes)
	first, err := a.inspection.EvidenceStatus(ctx)
	if err != nil {
		return authoring.Stage{}, err
	}
	if first.Status != "current" || first.ReceiptSHA256 != p.Manifest().BaseReceipt {
		return authoring.Stage{}, authoring.ErrStale
	}
	inputs, sources, plan, err := readStageInputs(ctx, a.inspection, first)
	if err != nil {
		return authoring.Stage{}, err
	}
	stage, err := authoring.StageInputs(ctx, s.parent, a.binding, p, digest, first.ReceiptSHA256, plan, inputs, sources)
	if err != nil {
		return authoring.Stage{}, err
	}
	return finishStage(ctx, a.inspection, first, stage)
}

// StageBaseline records the exact current original input inventory without
// a proposal or manuscript mutation. This remains operator-only staging.
func (s *StagingService) StageBaseline(ctx context.Context, expectedReceipt string) (authoring.Stage, error) {
	if s == nil || s.authoring == nil || len(expectedReceipt) != 64 {
		return authoring.Stage{}, authoring.ErrDenied
	}
	a := s.authoring
	ctx = evidence.WithReadBudget(ctx, MaxInspectionBytes)
	first, err := a.inspection.EvidenceStatus(ctx)
	if err != nil {
		return authoring.Stage{}, err
	}
	if first.Status != "current" || first.ReceiptSHA256 != expectedReceipt {
		return authoring.Stage{}, authoring.ErrStale
	}
	inputs, sources, plan, err := readStageInputs(ctx, a.inspection, first)
	if err != nil {
		return authoring.Stage{}, err
	}
	stage, err := authoring.StageBaselineInputs(ctx, s.parent, a.binding, first.ReceiptSHA256, plan, inputs, sources)
	if err != nil {
		return authoring.Stage{}, err
	}
	return finishStage(ctx, a.inspection, first, stage)
}

func readStageInputs(ctx context.Context, inspection *Inspection, first evidence.Result) (map[string]string, map[string][]byte, string, error) {
	inputs, plan, err := evidence.RecordedInputs(ctx, inspection.root, inspection.run, first)
	if err != nil {
		return nil, nil, "", err
	}
	if len(inputs) > authoring.MaxStageEntries {
		return nil, nil, "", authoring.ErrLimit
	}
	sources := map[string][]byte{}
	remaining := authoring.MaxStageBytes
	for name, sha := range inputs {
		if err := ctx.Err(); err != nil {
			return nil, nil, "", err
		}
		if sha == "directory" || sha == "absent" {
			continue
		}
		data, err := evidence.ReadVerifiedInput(ctx, inspection.root, inspection.run, name, first, int64(max(1, min(remaining, authoring.MaxStageFile))))
		if err != nil {
			return nil, nil, "", err
		}
		remaining -= len(data)
		if remaining < 0 {
			return nil, nil, "", authoring.ErrLimit
		}
		sources[name] = data
	}
	return inputs, sources, plan, nil
}

func finishStage(ctx context.Context, inspection *Inspection, first evidence.Result, stage authoring.Stage) (authoring.Stage, error) {
	second, err := inspection.EvidenceStatus(ctx)
	if err != nil || second.Status != "current" || second.ReceiptSHA256 != first.ReceiptSHA256 || ctx.Err() != nil {
		_ = os.RemoveAll(stage.Directory)
		if err != nil {
			return authoring.Stage{}, err
		}
		if err := ctx.Err(); err != nil {
			return authoring.Stage{}, err
		}
		return authoring.Stage{}, authoring.ErrStale
	}
	return stage, nil
}
