package operations

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"

	"github.com/blackwell-systems/bibliomatics/internal/document"
	"github.com/blackwell-systems/bibliomatics/internal/workspace"
)

const (
	parserOutputLimit = 8 << 20
	parserLogLimit    = 64 << 10
	controlLimit      = 16 << 10
)

var (
	ErrBackendUnavailable = errors.New("restricted parser backend unavailable")
	ErrParserOutput       = errors.New("invalid restricted parser output")
)

// parserProfile is operator-owned and deliberately not a transport request.
// Only a reviewed, local image containing the fixed parser script is supported.
type parserProfile struct {
	imageID         string
	entry           string
	hostEnvelope    bool
	backend         backendIdentity
	podman          podmanScope
	podmanStorage   podmanStoragePolicy
	podmanAggregate podmanAggregatePolicy
	podmanParallel  bool
	podmanOwner     bool
}

func (p parserProfile) valid() bool {
	return p.backend.valid() && p.validBackendScope() && strings.HasPrefix(p.imageID, "sha256:") &&
		digestPattern.MatchString(strings.TrimPrefix(p.imageID, "sha256:")) &&
		validInputPath(p.entry) && strings.HasSuffix(p.entry, ".adoc")
}

// cappedStream retains at most limit bytes, stops retaining bytes on overflow
// and cancels the attachment. The daemon cleanup is independent of this context.
type cappedStream struct {
	buffer   bytes.Buffer
	limit    int
	overflow bool
	cancel   context.CancelFunc
}

func (w *cappedStream) Write(p []byte) (int, error) {
	n := min(len(p), w.limit-w.buffer.Len())
	if n > 0 {
		_, _ = w.buffer.Write(p[:n])
	}
	if n < len(p) {
		w.overflow = true
		w.cancel()
	}
	return len(p), nil
}

// parserResult is not a receipt or a job completion. An eventual durable
// manager must persist verified artifacts and independently authorize work.
type parserResult struct {
	Document []byte
}

// runRestrictedParser is an internal experimental backend. It is not wired
// to any transport. The durable manager uses the attempt-aware variant.
// A trusted local Docker daemon, reviewed image and private staging parent
// are preconditions, not guarantees against hostile privileged host writers.
func runRestrictedParser(ctx context.Context, p parserProfile, root, parent workspace.Root, names []string, limits SnapshotLimits, expected string) (parserResult, error) {
	return runParserAttempt(ctx, p, root, parent, names, limits, expected, nil)
}

// attemptBinding is supplied only by the internal durable manager. The
// unique name is persisted before create and the exact ID before start.
type attemptBinding struct {
	jobID      string
	binding    string
	bindDaemon func(string) error
	recordID   func(string) error
}

// parserBackend is internal and operator-selected. The common runner owns
// input staging and semantic validation, and the durable manager owns evidence
// and reservations. executeStaged must call verify before returning success,
// and confirm runtime cleanup independently of the attachment context.
// No arbitrary command or backend selector is accepted from a transport.
type parserBackend interface {
	available() error
	executeStaged(context.Context, parserProfile, workspace.Root, string, *attemptBinding, func([]byte) error) (parserResult, error)
	reconcile(context.Context, string, Job, parserProfile) (recoveryObservation, error)
}

// Only fixed internal operator profiles are selectable. No public Podman
// configuration or automatic fallback is provided.
func selectedParserBackend(p parserProfile) parserBackend {
	if !p.backend.valid() || !p.validBackendScope() {
		return nil
	}
	if p.backend.Kind == "podman" {
		return selectPodmanBackend(p)
	}
	return dockerParserBackend{identity: p.backend}
}

func runParserAttempt(ctx context.Context, p parserProfile, root, parent workspace.Root, names []string, limits SnapshotLimits, expected string, attempt *attemptBinding) (parserResult, error) {
	return runParserAttemptWithBackend(ctx, selectedParserBackend(p), p, root, parent, names, limits, expected, attempt)
}

func runParserAttemptWithBackend(ctx context.Context, backend parserBackend, p parserProfile, root, parent workspace.Root, names []string, limits SnapshotLimits, expected string, attempt *attemptBinding) (result parserResult, err error) {
	if backend == nil {
		return parserResult{}, ErrBackendUnavailable
	}
	if attempt != nil && (!jobIDPattern.MatchString(attempt.jobID) || !digestPattern.MatchString(attempt.binding) || (attempt.recordID == nil || attempt.bindDaemon == nil)) {
		return parserResult{}, ErrInvalid
	}
	if runtime.GOOS != "linux" || os.Getuid() <= 0 || !p.valid() {
		return parserResult{}, fmt.Errorf("%w: Linux nonroot identity and fixed image profile required", ErrBackendUnavailable)
	}
	if err := ctx.Err(); err != nil {
		return parserResult{}, err
	}
	allowedEntry := false
	for _, name := range names {
		if name == p.entry {
			allowedEntry = true
		}
	}
	if !allowedEntry {
		return parserResult{}, ErrDenied
	}
	if err := backend.available(); err != nil {
		return parserResult{}, err
	}
	stage, err := stageInputs(ctx, root, parent, names, limits, expected)
	if err != nil {
		return parserResult{}, err
	}
	defer func() {
		if errors.Is(err, ErrQuarantined) {
			return
		}
		if e := os.RemoveAll(stage); e != nil {
			err = errors.Join(err, ErrQuarantined)
			result = parserResult{}
		}
	}()
	var verifiedDocument []byte
	verificationCalls := 0
	result, err = backend.executeStaged(ctx, p, parent, stage, attempt, func(raw []byte) error {
		verificationCalls++
		if verificationCalls != 1 || len(raw) > parserOutputLimit {
			return ErrParserOutput
		}
		if err := validateParserDocument(raw, p.entry, names); err != nil {
			return err
		}
		stagedRoot, err := workspace.Open(stage)
		if err != nil {
			return err
		}
		for _, candidate := range []workspace.Root{stagedRoot, root} {
			m, err := CaptureInputs(ctx, candidate, names, limits)
			if err != nil {
				return err
			}
			if m.Digest() != expected {
				return ErrStale
			}
		}
		verifiedDocument = append([]byte(nil), raw...)
		return nil
	})
	if err != nil {
		return parserResult{}, err
	}
	if verificationCalls != 1 || len(verifiedDocument) == 0 || !bytes.Equal(verifiedDocument, result.Document) {
		return parserResult{}, ErrQuarantined
	}
	return parserResult{Document: verifiedDocument}, nil
}

// The initial profile supports only present, explicitly allowlisted
// inputs. A missing optional include in the staged copy could otherwise
// hide an existing source file omitted from the registration.
func validateParserDocument(raw []byte, entry string, names []string) error {
	doc, err := document.Decode(raw)
	if err != nil || doc.Format != "asciidoc" || doc.Entry != entry || doc.Parser == nil ||
		doc.Parser.Name != "asciidoctor" || doc.Parser.Version != "2.0.23" ||
		len(doc.Nodes) == 0 || doc.Nodes[0].Kind != "document" || len(doc.Findings()) != 0 {
		return fmt.Errorf("%w: semantic snapshot validation failed", ErrParserOutput)
	}
	allowed := map[string]bool{}
	for _, name := range names {
		allowed[name] = true
	}
	if !allowed[entry] || len(doc.MissingOptional) != 0 {
		return ErrParserOutput
	}
	for _, name := range doc.Includes {
		if !allowed[name] {
			return ErrParserOutput
		}
	}
	for _, event := range doc.IncludeEvents {
		if event.State != "present" || !allowed[event.Path] {
			return ErrParserOutput
		}
	}
	for _, node := range doc.Nodes {
		if node.Path != "" && !allowed[node.Path] {
			return ErrParserOutput
		}
	}
	return nil
}

// Keep this package's output bound explicit, even if a writer changes later.
var _ io.Writer = (*cappedStream)(nil)
