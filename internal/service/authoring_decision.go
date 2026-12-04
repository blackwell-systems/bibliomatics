package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"

	"github.com/blackwell-systems/bibliomatics/internal/authoring"
)

var ErrReviewConflict = errors.New("proposal already has a different recorded decision")

var reviewDigest = regexp.MustCompile(`^[a-f0-9]{64}$`)

const maxReviewRecord = 8192

// DecisionStore is an explicit trusted local operator binding. It is not
// exposed through MCP, Studio or ordinary inspection. Possession of an
// inspection credential does not grant access to this service.
type DecisionStore struct {
	review *ReviewService
	dir    string
}

func BindDecisions(review *ReviewService, directory string) (*DecisionStore, error) {
	// The no-replace link and directory-sync contract is initially Linux
	// only. Actual deployment filesystem durability remains a separate gate.
	if runtime.GOOS != "linux" || review == nil || review.staging == nil || review.verification == nil || !filepath.IsAbs(directory) {
		return nil, authoring.ErrDenied
	}
	dir, err := filepath.EvalSymlinks(directory)
	if err != nil {
		return nil, err
	}
	for _, other := range []string{review.staging.parent, string(review.staging.authoring.inspection.root), string(review.verification.root)} {
		if overlaps(dir, other) {
			return nil, authoring.ErrDenied
		}
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return nil, authoring.ErrDenied
	}
	return &DecisionStore{review: review, dir: dir}, nil
}

// DraftDecision deliberately records a decision on draft content only.
// No claimed reviewer identity, release approval or application grant.
type DraftDecision struct {
	SchemaVersion int            `json:"schema_version"`
	Review        ReviewIdentity `json:"review"`
	Outcome       string         `json:"outcome"`
	Authority     string         `json:"authority"`
}

type DecisionResult struct {
	Record DraftDecision `json:"record"`
	Digest string        `json:"decision_sha256"`
	Replay bool          `json:"replay"`
}

// Record requires the exact review identity presented to the operator.
// Review inputs are checked again, even for an identical retry. The
// operator is trusted by construction, not authenticated by a name field.
func (s *DecisionStore) Record(ctx context.Context, p *authoring.Proposal, stage authoring.Stage, expected ReviewIdentity, outcome string) (DecisionResult, error) {
	if s == nil || s.review == nil {
		return DecisionResult{}, authoring.ErrDenied
	}
	if outcome != "accept_draft" && outcome != "reject_draft" {
		return DecisionResult{}, authoring.ErrInvalid
	}
	actual, err := s.review.Inspect(ctx, p, stage, expected.Verification)
	if err != nil {
		return DecisionResult{}, err
	}
	if actual != expected || actual.ReleaseApproved {
		return DecisionResult{}, authoring.ErrStale
	}
	record := DraftDecision{SchemaVersion: 1, Review: actual, Outcome: outcome, Authority: "trusted_local_operator"}
	return commitDecision(ctx, s.dir, record)
}

func decisionBytes(record DraftDecision) ([]byte, error) {
	if record.SchemaVersion != 1 || record.Review.SchemaVersion != 1 || record.Review.ReleaseApproved ||
		(record.Outcome != "accept_draft" && record.Outcome != "reject_draft") ||
		record.Authority != "trusted_local_operator" || record.Review.Edition == "" {
		return nil, authoring.ErrInvalid
	}
	for _, value := range []string{record.Review.Publication, record.Review.BaseReceipt, record.Review.Proposal,
		record.Review.Candidate, record.Review.Verification, record.Review.PlanSHA256} {
		if !reviewDigest.MatchString(value) {
			return nil, authoring.ErrInvalid
		}
	}
	if record.Review.BaseReceipt == record.Review.Verification {
		return nil, authoring.ErrInvalid
	}
	raw, err := json.Marshal(record)
	if err != nil {
		return nil, err
	}
	if len(raw) > maxReviewRecord {
		return nil, authoring.ErrLimit
	}
	return raw, nil
}

func syncDecisionDir(dir string) error {
	f, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}

func readDecisionFile(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > maxReviewRecord {
		return nil, authoring.ErrInvalid
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, maxReviewRecord+1))
	if len(raw) > maxReviewRecord {
		return nil, authoring.ErrLimit
	}
	return raw, err
}

// commitDecision uses a synced temporary file and an atomic no-replace
// link. Concurrent competing decisions cannot overwrite the winner.
// A failure after link may be ambiguous; retry the identical record.
// No context error is returned after successful durable acknowledgment.
func commitDecision(ctx context.Context, dir string, record DraftDecision) (DecisionResult, error) {
	if err := ctx.Err(); err != nil {
		return DecisionResult{}, err
	}
	raw, err := decisionBytes(record)
	if err != nil {
		return DecisionResult{}, err
	}
	sum := sha256.Sum256(raw)
	result := DecisionResult{Record: record, Digest: hex.EncodeToString(sum[:])}
	target := filepath.Join(dir, record.Review.Proposal+".json")
	replay := func() (DecisionResult, error) {
		existing, err := readDecisionFile(target)
		if err != nil {
			return DecisionResult{}, err
		}
		if !bytes.Equal(existing, raw) {
			return DecisionResult{}, ErrReviewConflict
		}
		if err := syncDecisionDir(dir); err != nil {
			return DecisionResult{}, err
		}
		result.Replay = true
		return result, nil
	}
	if _, err := os.Lstat(target); err == nil {
		return replay()
	} else if !os.IsNotExist(err) {
		return DecisionResult{}, err
	}
	f, err := os.CreateTemp(dir, ".decision-")
	if err != nil {
		return DecisionResult{}, err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(raw)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return DecisionResult{}, err
	}
	if closeErr != nil {
		return DecisionResult{}, closeErr
	}
	if err := ctx.Err(); err != nil {
		return DecisionResult{}, err
	}
	if err := os.Link(f.Name(), target); err != nil {
		if os.IsExist(err) {
			return replay()
		}
		return DecisionResult{}, err
	}
	if err := syncDecisionDir(dir); err != nil {
		return DecisionResult{}, err
	}
	return result, nil
}
