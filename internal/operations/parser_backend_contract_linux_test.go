//go:build linux

package operations

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/blackwell-systems/bibliomatics/internal/workspace"
)

type parserBackendProbe struct {
	unavailable error
	execute     func(string, func([]byte) error) (parserResult, error)
}

func (p parserBackendProbe) available() error { return p.unavailable }

func (p parserBackendProbe) executeStaged(_ context.Context, _ parserProfile, _ workspace.Root, stage string, _ *attemptBinding, verify func([]byte) error) (parserResult, error) {
	return p.execute(stage, verify)
}

func (parserBackendProbe) reconcile(context.Context, string, Job, parserProfile) (recoveryObservation, error) {
	return recoveryObservation{}, ErrBackendUnavailable
}

func TestParserBackendVerificationBoundary(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("the restricted parser requires a nonroot owner")
	}
	if _, ok := selectedParserBackend(parserProfile{}).(dockerParserBackend); !ok {
		t.Fatal("unexpected default backend")
	}
	const valid = `{"schema_version":1,"format":"asciidoc","entry":"book.adoc","parser":{"name":"asciidoctor","version":"2.0.23"},"nodes":[{"kind":"document","path":"book.adoc"}],"anchors":[],"inline":[],"includes":[]}`
	for _, mode := range []string{"success", "missing-verification", "changed-result", "duplicate-verification", "invalid-document", "unavailable", "uncertain"} {
		t.Run(mode, func(t *testing.T) {
			root, parent := snapshotFixture(t)
			ctx := context.Background()
			names := []string{"book.adoc"}
			limits := SnapshotLimits{Files: 1, FileBytes: 1024, Bytes: 1024}
			input, err := CaptureInputs(ctx, root, names, limits)
			if err != nil {
				t.Fatal(err)
			}
			var want error
			probe := parserBackendProbe{execute: func(stage string, verify func([]byte) error) (parserResult, error) {
				if _, err := os.Stat(filepath.Join(stage, "book.adoc")); err != nil {
					t.Fatal("missing staged input", err)
				}
				if _, err := os.Stat(filepath.Join(stage, "secret")); !os.IsNotExist(err) {
					t.Fatal("unregistered input staged", err)
				}
				raw := []byte(valid)
				switch mode {
				case "missing-verification":
					return parserResult{Document: raw}, nil
				case "uncertain":
					return parserResult{}, ErrQuarantined
				case "invalid-document":
					return parserResult{}, verify([]byte("invalid"))
				case "unavailable":
					t.Fatal("unavailable backend executed")
				}
				if err := verify(raw); err != nil {
					return parserResult{}, err
				}
				switch mode {
				case "changed-result":
					raw[0] = 'x'
				case "duplicate-verification":
					_ = verify(raw)
				}
				return parserResult{Document: raw}, nil
			}}
			switch mode {
			case "missing-verification", "changed-result", "duplicate-verification", "uncertain":
				want = ErrQuarantined
			case "invalid-document":
				want = ErrParserOutput
			case "unavailable":
				probe.unavailable = ErrBackendUnavailable
				want = ErrBackendUnavailable
			}
			result, err := runParserAttemptWithBackend(ctx, probe, parserProfile{imageID: "sha256:" + digest("a"), entry: "book.adoc"}, root, parent, names, limits, input.Digest(), nil)
			if !errors.Is(err, want) {
				t.Fatal("unexpected outcome", err, want)
			}
			if want == nil && string(result.Document) != valid || want != nil && len(result.Document) != 0 {
				t.Fatal("unexpected result bytes")
			}
			entries, err := os.ReadDir(string(parent))
			if err != nil || errors.Is(want, ErrQuarantined) && len(entries) != 1 || !errors.Is(want, ErrQuarantined) && len(entries) != 0 {
				t.Fatal("scratch retention mismatch", entries, err)
			}
		})
	}
}
