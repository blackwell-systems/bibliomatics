package evidence

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/blackwell-systems/bibliomatics/internal/workspace"
)

// ErrArtifactChanged indicates that inspected bytes no longer match the
// previously verified receipt.
var ErrArtifactChanged = errors.New("artifact or receipt changed during inspection")

// ErrArtifactMissing means the receipt did not record the requested file.
var ErrArtifactMissing = errors.New("artifact is not recorded in receipt")

// ErrFileLimit identifies a bounded inspection file that is too large.
var ErrFileLimit = errors.New("evidence file exceeds inspection byte limit")

const maxReceiptRead = 32 << 20

func readLimited(ctx context.Context, path string, limit int64) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("expected regular evidence file")
	}
	if info.Size() > limit {
		return nil, ErrFileLimit
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(contextReader{ctx: ctx, r: f}, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, ErrFileLimit
	}
	return b, ctx.Err()
}

func byteDigest(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// ReadVerifiedArtifact reads a bounded artifact from a previously verified
// current receipt and checks the exact returned bytes against that receipt.
// Callers must independently recheck freshness after interpreting the bytes.
// Artifact names are trusted service configuration, never arbitrary client paths.
func ReadVerifiedArtifact(ctx context.Context, root workspace.Root, run, name string, current Result, limit int64) ([]byte, error) {
	if current.Status != "current" || !validHash(current.ReceiptSHA256) || !validPath(run) || !validPath(name) || limit <= 0 || limit > 64<<20 {
		return nil, fmt.Errorf("invalid verified artifact request")
	}
	want, err := RecordedArtifactDigest(ctx, root, run, name, current)
	if err != nil {
		return nil, err
	}
	artifactPath, err := root.Resolve("", run+"/artifacts/"+name)
	if err != nil {
		return nil, err
	}
	b, err := readLimited(ctx, artifactPath, limit)
	if err != nil {
		return nil, err
	}
	if byteDigest(b) != want {
		return nil, ErrArtifactChanged
	}
	return b, nil
}

// RecordedArtifactDigest returns a regular-file digest from the exact current
// receipt. It does not read the artifact itself. Callers must independently
// verify the evidence before and after using this metadata.
func RecordedArtifactDigest(ctx context.Context, root workspace.Root, run, name string, current Result) (string, error) {
	if current.Status != "current" || !validHash(current.ReceiptSHA256) || !validPath(run) || !validPath(name) {
		return "", fmt.Errorf("invalid recorded artifact request")
	}
	receiptPath, err := root.Resolve("", run+"/receipt.json")
	if err != nil {
		return "", err
	}
	raw, err := readLimited(ctx, receiptPath, maxReceiptRead)
	if err != nil {
		return "", err
	}
	if byteDigest(raw) != current.ReceiptSHA256 {
		return "", ErrArtifactChanged
	}
	var receipt Receipt
	if err := decode(raw, &receipt); err != nil {
		return "", err
	}
	want, ok := receipt.Artifacts[name]
	if !ok {
		return "", ErrArtifactMissing
	}
	if !validHash(want) {
		return "", fmt.Errorf("recorded artifact is not a regular file")
	}
	return want, ctx.Err()
}

// ErrInputMissing means the exact path was not a recorded regular input.
var ErrInputMissing = errors.New("input is not a recorded regular file")

// ReadVerifiedInput reads a named regular input against the exact receipt.
// The caller must authorize the path separately and verify current evidence
// before and after interpreting bytes. It does not establish write authority.
func ReadVerifiedInput(ctx context.Context, root workspace.Root, run, name string, current Result, limit int64) ([]byte, error) {
	if current.Status != "current" || !validHash(current.ReceiptSHA256) || !validPath(run) || !validPath(name) || limit <= 0 || limit > 64<<20 {
		return nil, fmt.Errorf("invalid verified input request")
	}
	receiptPath, err := root.Resolve("", run+"/receipt.json")
	if err != nil {
		return nil, err
	}
	raw, err := readLimited(ctx, receiptPath, maxReceiptRead)
	if err != nil {
		return nil, err
	}
	if byteDigest(raw) != current.ReceiptSHA256 {
		return nil, ErrArtifactChanged
	}
	var receipt Receipt
	if err := decode(raw, &receipt); err != nil {
		return nil, err
	}
	want := receipt.Inputs[name]
	if !validHash(want) {
		return nil, ErrInputMissing
	}
	sourcePath, err := root.Resolve("", name)
	if err != nil {
		return nil, err
	}
	b, err := readLimited(ctx, sourcePath, limit)
	if err != nil {
		return nil, err
	}
	if byteDigest(b) != want {
		return nil, ErrArtifactChanged
	}
	return b, ctx.Err()
}

// RecordedInputs returns the exact receipt's input identities and plan hash.
// This metadata is not a freshness check or authorization to expose bytes.
func RecordedInputs(ctx context.Context, root workspace.Root, run string, current Result) (map[string]string, string, error) {
	if current.Status != "current" || !validHash(current.ReceiptSHA256) || !validPath(run) {
		return nil, "", fmt.Errorf("invalid input snapshot request")
	}
	p, err := root.Resolve("", run+"/receipt.json")
	if err != nil {
		return nil, "", err
	}
	raw, err := readLimited(ctx, p, maxReceiptRead)
	if err != nil {
		return nil, "", err
	}
	if byteDigest(raw) != current.ReceiptSHA256 {
		return nil, "", ErrArtifactChanged
	}
	var receipt Receipt
	if err := decode(raw, &receipt); err != nil {
		return nil, "", err
	}
	if receipt.Edition != current.Edition || !validHash(receipt.PlanSHA256) || receipt.Inputs == nil {
		return nil, "", ErrArtifactChanged
	}
	if err := validateSnapshot(receipt.Inputs, true); err != nil {
		return nil, "", err
	}
	return receipt.Inputs, receipt.PlanSHA256, ctx.Err()
}
