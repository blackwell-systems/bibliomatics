package operations

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/blackwell-systems/technical-book-toolkit/internal/document"
	"github.com/blackwell-systems/technical-book-toolkit/internal/workspace"
)

func TestParserCreateProfile(t *testing.T) {
	p := parserProfile{imageID: "sha256:" + digest("a"), entry: "book.adoc"}
	stage := filepath.Join(t.TempDir(), "stage")
	args, err := parserCreateArgs(p, stage, 1000, 1000)
	if err != nil {
		t.Fatal(err)
	}
	for _, required := range []string{"--network=none", "--ipc=none", "--read-only", "--cap-drop=ALL", "--security-opt=no-new-privileges", "--memory=256m", "--memory-swap=256m", "--cpus=1", "--pids-limit=64", "--log-driver=none", "--pull=never", "--restart=no", "--no-healthcheck", "--entrypoint=/usr/local/bin/ruby", "1000:1000"} {
		if !slices.Contains(args, required) {
			t.Fatal("missing restriction", required)
		}
	}
	if !reflect.DeepEqual(args[len(args)-4:], []string{p.imageID, "/opt/booktool/asciidoc_ast.rb", "/input", "book.adoc"}) {
		t.Fatal("unexpected invocation", args)
	}
	for _, bad := range []parserProfile{
		{imageID: "ruby:latest", entry: "book.adoc"},
		{imageID: p.imageID, entry: "../secret.adoc"},
		{imageID: p.imageID, entry: "book.sh"},
	} {
		if _, err := parserCreateArgs(bad, stage, 1000, 1000); !errors.Is(err, ErrInvalid) {
			t.Fatal("accepted invalid profile", err)
		}
	}
	if _, err := parserCreateArgs(p, stage, 0, 0); !errors.Is(err, ErrInvalid) {
		t.Fatal("accepted root identity", err)
	}
}

func TestParserOutputLimit(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	w := &cappedStream{limit: 4, cancel: cancel}
	if n, err := w.Write([]byte("1234")); n != 4 || err != nil || ctx.Err() != nil {
		t.Fatal(n, err)
	}
	if n, err := w.Write([]byte("5678")); n != 4 || err != nil || !w.overflow || ctx.Err() != context.Canceled || w.buffer.String() != "1234" {
		t.Fatal(n, err, w.buffer.String())
	}
}

// Opt-in actual Docker test. No process starts during the regular unit suite.
func TestRestrictedParserIntegration(t *testing.T) {
	image := os.Getenv("BOOKTOOL_ISOLATED_PARSER_IMAGE")
	if image == "" {
		t.Skip("requires the reviewed isolated parser fixture image")
	}
	root, err := workspace.Open("../../examples/quickstart")
	if err != nil {
		t.Fatal(err)
	}
	parent, err := workspace.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	names := []string{"book.adoc", "hello.go"}
	limits := SnapshotLimits{Files: 2, FileBytes: 1 << 20, Bytes: 2 << 20}
	ctx := context.Background()
	m, err := CaptureInputs(ctx, root, names, limits)
	if err != nil {
		t.Fatal(err)
	}
	p := parserProfile{imageID: image, entry: "book.adoc"}
	result, err := runRestrictedParser(ctx, p, root, parent, names, limits, m.Digest())
	if err != nil {
		t.Fatal(err)
	}
	d, err := document.Decode(result.Document)
	if err != nil || !slices.Contains(d.Anchors(), "hello") || !slices.Contains(d.Includes, "hello.go") {
		t.Fatal(d.Entry, d.Includes, err)
	}
	if !strings.Contains(string(result.Document), "greeting") {
		t.Fatal("missing expected fixture text")
	}
	entries, err := os.ReadDir(string(parent))
	if err != nil || len(entries) != 0 {
		t.Fatal("staging cleanup failed", entries, err)
	}
}

func TestRestrictedParserIsolationProbes(t *testing.T) {
	image := os.Getenv("BOOKTOOL_ISOLATION_PROBE_IMAGE")
	if image == "" {
		t.Skip("requires the disposable isolation probe image")
	}
	t.Setenv("BOOKTOOL_PROBE_HOST_SECRET", "host-only-test-marker")
	root, err := workspace.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	parent, err := workspace.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		entry string
		want  error
	}{
		{"probe.adoc", nil},
		{"stdout.adoc", ErrCapacity},
		{"stderr.adoc", ErrCapacity},
		{"invalid.adoc", ErrParserOutput},
		{"failed.adoc", ErrParserOutput},
	} {
		t.Run(tc.entry, func(t *testing.T) {
			const input = "fixture"
			filename := filepath.Join(string(root), tc.entry)
			if err := os.WriteFile(filename, []byte(input), 0600); err != nil {
				t.Fatal(err)
			}
			ctx := context.Background()
			names := []string{tc.entry}
			limits := SnapshotLimits{Files: 1, FileBytes: 1024, Bytes: 1024}
			m, err := CaptureInputs(ctx, root, names, limits)
			if err != nil {
				t.Fatal(err)
			}
			result, err := runRestrictedParser(ctx, parserProfile{imageID: image, entry: tc.entry}, root, parent, names, limits, m.Digest())
			if !errors.Is(err, tc.want) || errors.Is(err, ErrQuarantined) {
				t.Fatal("unexpected backend outcome", err, "want", tc.want)
			}
			if (len(result.Document) > 0) != (tc.want == nil) {
				t.Fatal("failed or missing result was exposed")
			}
			data, err := os.ReadFile(filename)
			if err != nil || string(data) != input {
				t.Fatal("source changed", err)
			}
			entries, err := os.ReadDir(string(parent))
			if err != nil || len(entries) != 0 {
				t.Fatal("staging cleanup failed", entries, err)
			}
			// This test runs on a disposable CI daemon. Never remove containers
			// by broad label; the production backend removes only its exact ID.
			raw, err := exec.Command("/usr/bin/docker", "--host", "unix:///var/run/docker.sock", "ps", "-a", "--filter", "label=org.booktool.restricted-parser=true", "--format", "{{.ID}}").Output()
			if err != nil || strings.TrimSpace(string(raw)) != "" {
				t.Fatal("container cleanup failed", string(raw), err)
			}
		})
	}
}

// Test both the older explicit null and newer omitted volume declarations.
func TestParserImageConfig(t *testing.T) {
	id := "sha256:" + digest("a")
	for _, config := range []string{`{}`, `{"Volumes":null}`, `{"Volumes":{}}`, `{"Env":["HOME=/root"]}`} {
		if !validParserImage([]byte(id+" "+config), id) {
			t.Fatal("rejected volume-free image", config)
		}
	}
	for _, config := range []string{`null`, `[]`, `{"Volumes":{"/output":{}}}`, `{"Volumes":[]}`, `{"Volumes":"none"}`, `{"volumes":{"/output":{}}}`, `{}` + "{}"} {
		if validParserImage([]byte(id+" "+config), id) {
			t.Fatal("accepted invalid or volume-declaring image", config)
		}
	}
	if validParserImage([]byte("sha256:"+digest("b")+" {}"), id) {
		t.Fatal("accepted wrong image identity")
	}
}

func TestRestrictedParserCancellation(t *testing.T) {
	image := os.Getenv("BOOKTOOL_ISOLATION_PROBE_IMAGE")
	if image == "" {
		t.Skip("requires disposable isolation probe image")
	}
	root, err := workspace.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	parent, err := workspace.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	const entry = "cancel.adoc"
	if err := os.WriteFile(filepath.Join(string(root), entry), []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	names := []string{entry}
	limits := SnapshotLimits{Files: 1, FileBytes: 1024, Bytes: 1024}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	m, err := CaptureInputs(ctx, root, names, limits)
	if err != nil {
		t.Fatal(err)
	}
	type outcome struct {
		result parserResult
		err    error
	}
	done := make(chan outcome, 1)
	go func() {
		result, err := runRestrictedParser(ctx, parserProfile{imageID: image, entry: entry}, root, parent, names, limits, m.Digest())
		done <- outcome{result, err}
	}()
	// Observe a running container before canceling, so this does not merely
	// exercise cancellation before creation. The test daemon is disposable.
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	var id string
wait:
	for {
		select {
		case out := <-done:
			t.Fatal("backend exited before running cancellation", out.err)
		case <-ctx.Done():
			t.Error("running container not observed")
			break wait
		case <-ticker.C:
			raw, err := exec.CommandContext(ctx, "/usr/bin/docker", "--host", "unix:///var/run/docker.sock", "ps", "--no-trunc", "--filter", "label=org.booktool.restricted-parser=true", "--format", "{{.ID}}").Output()
			if err != nil {
				continue
			}
			id = strings.TrimSpace(string(raw))
			if digestPattern.MatchString(id) {
				break wait
			}
		}
	}
	cancel()
	select {
	case out := <-done:
		if !errors.Is(out.err, context.Canceled) || errors.Is(out.err, ErrQuarantined) || len(out.result.Document) != 0 {
			t.Fatal("cancellation or cleanup not confirmed", out.err)
		}
	case <-time.After(45 * time.Second):
		t.Fatal("backend did not complete cleanup")
	}
	raw, err := exec.Command("/usr/bin/docker", "--host", "unix:///var/run/docker.sock", "ps", "-a", "--no-trunc", "--filter", "id="+id, "--format", "{{.ID}}").Output()
	if err != nil || strings.TrimSpace(string(raw)) != "" {
		t.Fatal("canceled container remained", err)
	}
	entries, err := os.ReadDir(string(parent))
	if err != nil || len(entries) != 0 {
		t.Fatal("staging cleanup failed", entries, err)
	}
}

// Verify the initial parser profile never mistakes an incomplete copied
// include set for a complete source snapshot.
func TestParserDependencyClosure(t *testing.T) {
	base := `{"schema_version":1,"format":"asciidoc","entry":"book.adoc","parser":{"name":"asciidoctor","version":"2.0.23"},"nodes":[{"kind":"document","path":"book.adoc"}],"anchors":[],"inline":[],"includes":["chapter.adoc"]}`
	if err := validateParserDocument([]byte(base), "book.adoc", []string{"book.adoc", "chapter.adoc"}); err != nil {
		t.Fatal(err)
	}
	if err := validateParserDocument([]byte(base), "book.adoc", []string{"book.adoc"}); !errors.Is(err, ErrParserOutput) {
		t.Fatal("accepted undeclared consumed include", err)
	}
	optional := strings.TrimSuffix(base, "}") + `,"missing_optional_includes":["optional.adoc"]}`
	if err := validateParserDocument([]byte(optional), "book.adoc", []string{"book.adoc", "chapter.adoc"}); !errors.Is(err, ErrParserOutput) {
		t.Fatal("accepted missing optional source", err)
	}
	present := strings.TrimSuffix(base, "}") + `,"include_events":[{"path":"extra.adoc","state":"present","selection":{}}]}`
	if err := validateParserDocument([]byte(present), "book.adoc", []string{"book.adoc", "chapter.adoc"}); !errors.Is(err, ErrParserOutput) {
		t.Fatal("accepted unregistered include event", err)
	}
}
