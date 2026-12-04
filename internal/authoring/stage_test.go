package authoring

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStageInputs(t *testing.T) {
	ctx := context.Background()
	b, req, sources := fixture(t)
	p, err := Prepare(ctx, b, req.BaseReceipt, req, sources)
	if err != nil {
		t.Fatal(err)
	}
	sources["book.adoc"] = []byte("unchanged")
	recorded := map[string]string{"chapters": "directory", "empty": "directory", "optional.adoc": "absent"}
	for name, data := range sources {
		recorded[name] = hash(data)
	}
	parent := t.TempDir()
	stage, err := StageInputs(ctx, parent, b, p, p.Digest(), req.BaseReceipt, strings.Repeat("c", 64), recorded, sources)
	if err != nil {
		t.Fatal(err)
	}
	m, err := VerifyStage(ctx, stage)
	if err != nil || m.Inputs["chapters/a.adoc"] != hash([]byte("after a")) || m.Inputs["book.adoc"] != recorded["book.adoc"] {
		t.Fatal(m, err)
	}
	root := filepath.Join(stage.Directory, "workspace")
	if raw, err := os.ReadFile(filepath.Join(root, "chapters", "a.adoc")); err != nil || string(raw) != "after a" {
		t.Fatal(string(raw), err)
	}
	if string(sources["chapters/a.adoc"]) != "before a" {
		t.Fatal("source changed")
	}
	if _, err := os.Stat(filepath.Join(root, "optional.adoc")); !os.IsNotExist(err) {
		t.Fatal("absent input created", err)
	}
	if err := os.WriteFile(filepath.Join(root, "extra.adoc"), []byte("extra"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyStage(ctx, stage); !errors.Is(err, ErrStale) {
		t.Fatal("extra file accepted", err)
	}
	if err := os.Remove(filepath.Join(root, "extra.adoc")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "chapters", "a.adoc"), []byte("tampered"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyStage(ctx, stage); !errors.Is(err, ErrStale) {
		t.Fatal("tampered file accepted", err)
	}
	recorded["chapters/A.adoc"] = recorded["chapters/a.adoc"]
	if _, err := StageInputs(ctx, parent, b, p, p.Digest(), req.BaseReceipt, strings.Repeat("c", 64), recorded, sources); !errors.Is(err, ErrInvalid) {
		t.Fatal("case alias accepted", err)
	}
}
