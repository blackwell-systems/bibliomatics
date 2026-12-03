//go:build linux

package operations

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/blackwell-systems/bibliomatics/internal/workspace"
)

func TestPodmanCreateProfile(t *testing.T) {
	p := parserProfile{imageID: "sha256:" + digest("a"), entry: "book.adoc"}
	args, err := podmanCreateArgs(p, "/private/stage", 1000, 1000)
	if err != nil {
		t.Fatal(err)
	}
	for _, flag := range []string{"--pull=never", "--network=none", "--userns=keep-id", "--read-only", "--read-only-tmpfs=false", "--image-volume=ignore", "--cap-drop=ALL", "--security-opt=no-new-privileges", "--cgroupns=private", "--memory=256m", "--memory-swap=256m", "--cpus=1", "--pids-limit=64", "--log-driver=none", "type=bind,source=/private/stage,destination=/input,ro,bind-nonrecursive"} {
		if !slices.Contains(args, flag) {
			t.Fatal("missing restriction", flag)
		}
	}
	if !slices.Equal(args[len(args)-4:], []string{p.imageID, "/opt/booktool/asciidoc_ast.rb", "/input", p.entry}) {
		t.Fatal("unexpected parser invocation", args)
	}
	if _, err := podmanCreateArgs(p, "/private/stage", 0, 0); !errors.Is(err, ErrInvalid) {
		t.Fatal("accepted root")
	}
	p.hostEnvelope = true
	if _, err := podmanCreateArgs(p, "/private/stage", 1000, 1000); !errors.Is(err, ErrInvalid) {
		t.Fatal("accepted unsupported aggregate envelope")
	}
}

func TestPodmanParserLifecycle(t *testing.T) {
	fixture := os.Getenv("BOOKTOOL_PODMAN_LIFECYCLE_SCOPE")
	if fixture == "" {
		t.Skip("requires disposable local Podman images")
	}
	scope := podmanScope{Home: filepath.Join(fixture, "home"), GraphRoot: filepath.Join(fixture, "graph"), RunRoot: filepath.Join(fixture, "run")}
	executable, err := runtimeExecutableDigest(podmanExecutable)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	identity, err := observePodmanScope(ctx, scope, executable)
	if err != nil {
		t.Fatal(err)
	}
	b := podmanParserExperiment{scope: scope, executable: executable, identity: identity}
	image := os.Getenv("BOOKTOOL_PODMAN_PARSER_IMAGE")
	probe := os.Getenv("BOOKTOOL_PODMAN_PROBE_IMAGE")
	for _, tc := range []struct {
		entry, image string
		want         error
	}{
		{"book.adoc", image, nil},
		{"probe.adoc", probe, nil},
		{"stdout.adoc", probe, ErrCapacity},
		{"stderr.adoc", probe, ErrCapacity},
		{"invalid.adoc", probe, ErrParserOutput},
		{"failed.adoc", probe, ErrParserOutput},
	} {
		t.Run(tc.entry, func(t *testing.T) {
			root, err := workspace.Open(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			input := "= Fixture\n\nHello.\n"
			if err := os.WriteFile(filepath.Join(string(root), tc.entry), []byte(input), 0600); err != nil {
				t.Fatal(err)
			}
			parent, err := workspace.Open(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			names := []string{tc.entry}
			limits := SnapshotLimits{Files: 1, FileBytes: 1024, Bytes: 1024}
			m, err := CaptureInputs(ctx, root, names, limits)
			if err != nil {
				t.Fatal(err)
			}
			t.Setenv("BOOKTOOL_PROBE_HOST_SECRET", "host-only-marker")
			p := parserProfile{imageID: tc.image, entry: tc.entry}
			out, err := runParserAttemptWithBackend(ctx, b, p, root, parent, names, limits, m.Digest(), nil)
			if !errors.Is(err, tc.want) || errors.Is(err, ErrQuarantined) {
				t.Fatal("unexpected parser outcome", err, "want", tc.want)
			}
			if (len(out.Document) > 0) != (tc.want == nil) {
				t.Fatal("unexpected result")
			}
			if current, err := b.list(ctx); err != nil || current != "" {
				t.Fatal("container remained", current, err)
			}
			if entries, err := os.ReadDir(string(parent)); err != nil || len(entries) != 0 {
				t.Fatal("staged scratch remained", entries, err)
			}
			if raw, err := os.ReadFile(filepath.Join(string(root), tc.entry)); err != nil || string(raw) != input {
				t.Fatal("source changed", err)
			}
		})
	}
}
