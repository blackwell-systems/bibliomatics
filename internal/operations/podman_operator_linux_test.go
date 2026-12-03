//go:build linux

package operations

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestPodmanOperatorPreflight(t *testing.T) {
	c := PodmanPreflightConfig{Mount: "/private", ImageID: "sha256:" + digest("a")}
	if !c.valid() {
		t.Fatal("valid diagnostic input rejected")
	}
	for _, mount := range []string{"", "/", "relative", "/private/../other", "/private,other"} {
		bad := c
		bad.Mount = mount
		if bad.valid() {
			t.Fatal("invalid mount accepted", mount)
		}
	}
	if os.Getenv("BOOKTOOL_PODMAN_CLI_ENVELOPE") != "1" {
		t.Skip("requires reviewed owner-service fixture")
	}
	c.Mount = os.Getenv("BOOKTOOL_PODMAN_STORAGE_MOUNT")
	c.ImageID = os.Getenv("BOOKTOOL_PODMAN_PARSER_IMAGE")
	report, err := InspectPodmanOperator(context.Background(), c)
	if err != nil || report.ExecutionEnabled || !report.EmptyInventory || report.Backend != "podman" ||
		!digestPattern.MatchString(report.ExecutableSHA256) || !digestPattern.MatchString(report.RuntimeScopeSHA256) ||
		!digestPattern.MatchString(report.StorageSHA256) || !digestPattern.MatchString(report.AggregateSHA256) {
		t.Fatal("diagnostic failed", report, err)
	}
	c.ImageID = "sha256:" + digest("0")
	if _, err := InspectPodmanOperator(context.Background(), c); err == nil {
		t.Fatal("missing image accepted")
	}
}


func TestPodmanOperatorSession(t *testing.T) {
	if os.Getenv("BOOKTOOL_PODMAN_CLI_ENVELOPE") != "1" {
		t.Skip("requires disposable owner-service fixture")
	}
	ctx := context.Background()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "book.adoc"), []byte("= Operator\n\nVerified rootless parser.\n"), 0600); err != nil {
		t.Fatal(err)
	}
	c := OperatorConfig{
		Root: root, Store: filepath.Join(t.TempDir(), "jobs"), ImageID: os.Getenv("BOOKTOOL_PODMAN_PARSER_IMAGE"),
		Entry: "book.adoc", Inputs: []string{"book.adoc"}, AllowParse: true,
		Backend: "podman", RuntimeMount: os.Getenv("BOOKTOOL_PODMAN_STORAGE_MOUNT"),
	}
	report, err := InspectPodmanOperator(ctx, PodmanPreflightConfig{Mount: c.RuntimeMount, ImageID: c.ImageID})
	if err != nil {
		t.Fatal(err)
	}
	c.PodmanReport = &report
	wrong := report
	wrong.RuntimeScopeSHA256 = digest("0")
	bad := c
	bad.PodmanReport = &wrong
	if _, err := InitOperator(ctx, bad); err == nil {
		t.Fatal("mismatched observation initialized store")
	}
	info, err := InitOperator(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	s, err := OpenOperator(c)
	if err != nil {
		t.Fatal(err)
	}
	const key = "podman-operator-0001"
	out, err := s.Run(ctx, info.InputSHA256, key)
	if err != nil || out.Job.State != Succeeded || out.Job.BackendKind != "podman" || out.Replay {
		s.Close()
		t.Fatal("operator run failed", out, err)
	}
	receipt, err := s.Result(ctx, out.Job.ID)
	if err != nil {
		s.Close()
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	bad = c
	bad.Backend, bad.RuntimeMount, bad.PodmanReport = "docker", "", nil
	if other, err := OpenOperator(bad); err == nil {
		other.Close()
		t.Fatal("Docker rebound Podman store")
	}
	s, err = OpenOperator(c)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	replay, err := s.Run(ctx, info.InputSHA256, key)
	if err != nil || !replay.Replay || replay.Job.ID != out.Job.ID {
		t.Fatal("replay changed", replay, err)
	}
	again, err := s.Result(ctx, out.Job.ID)
	if err != nil || again.ReceiptSHA256 != receipt.ReceiptSHA256 {
		t.Fatal("receipt changed on reopen", err)
	}
}
