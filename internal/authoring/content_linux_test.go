//go:build linux

package authoring

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestContentStoreRetainsExactCandidate(t *testing.T) {
	ctx := context.Background()
	b, req, sources := fixture(t)
	p, err := Prepare(ctx, b, req.BaseReceipt, req, sources)
	if err != nil {
		t.Fatal(err)
	}
	sources["assets/example.bin"] = []byte{0, 1, 255}
	recorded := map[string]string{"empty": "directory", "optional.adoc": "absent"}
	for name, raw := range sources {
		recorded[name] = hash(raw)
	}
	stage, err := StageInputs(ctx, t.TempDir(), b, p, p.Digest(), req.BaseReceipt, strings.Repeat("c", 64), recorded, sources)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	s, err := OpenContentStore(dir, b.publication, b.edition)
	if err != nil {
		t.Fatal(err)
	}
	type attempt struct {
		result ContentInstall
		err    error
	}
	attempts := make(chan attempt, 8)
	var wg sync.WaitGroup
	for i := 0; i < cap(attempts); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			result, err := s.Install(ctx, stage)
			attempts <- attempt{result: result, err: err}
		}()
	}
	wg.Wait()
	close(attempts)
	fresh, replays := 0, 0
	for a := range attempts {
		if a.err != nil || a.result.Digest != stage.Digest {
			t.Fatal(a)
		}
		if a.result.Replay {
			replays++
		} else {
			fresh++
		}
	}
	if fresh != 1 || replays != 7 {
		t.Fatal(fresh, replays)
	}
	if err := os.RemoveAll(stage.Directory); err != nil {
		t.Fatal(err)
	}
	reopened, err := OpenContentStore(dir, b.publication, b.edition)
	if err != nil {
		t.Fatal(err)
	}
	m, raw, err := reopened.ReadInputs(ctx, stage.Digest)
	if err != nil || m.Proposal != p.Digest() || m.Inputs["optional.adoc"] != "absent" ||
		m.Inputs["empty"] != "directory" || string(raw["chapters/a.adoc"]) != "after a" ||
		string(raw["assets/example.bin"]) != string(sources["assets/example.bin"]) {
		t.Fatal(m, err)
	}
	raw["chapters/a.adoc"][0] = 'X'
	_, again, err := reopened.ReadInputs(ctx, stage.Digest)
	if err != nil || string(again["chapters/a.adoc"]) != "after a" {
		t.Fatal("mutable returned data", err)
	}
	wrong, err := OpenContentStore(dir, b.publication, "dark")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := wrong.ReadInputs(ctx, stage.Digest); !errors.Is(err, ErrDenied) {
		t.Fatal("wrong scope accepted", err)
	}
	name := filepath.Join(dir, stage.Digest+".rev")
	f, err := os.OpenFile(name, os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write([]byte("trailing")); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if got, data, err := reopened.ReadInputs(ctx, stage.Digest); !errors.Is(err, ErrRevisionCorrupt) || data != nil || got.Proposal != "" {
		t.Fatal("partial corrupt archive exposed", err)
	}
}

func TestContentStoreRejectsStaleStage(t *testing.T) {
	ctx := context.Background()
	b, req, sources := fixture(t)
	p, err := Prepare(ctx, b, req.BaseReceipt, req, sources)
	if err != nil {
		t.Fatal(err)
	}
	recorded := map[string]string{}
	for name, raw := range sources {
		recorded[name] = hash(raw)
	}
	stage, err := StageInputs(ctx, t.TempDir(), b, p, p.Digest(), req.BaseReceipt, strings.Repeat("c", 64), recorded, sources)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	s, err := OpenContentStore(dir, b.publication, b.edition)
	if err != nil {
		t.Fatal(err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := s.Install(canceled, stage); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stage.Directory, "workspace", "chapters", "a.adoc"), []byte("tampered"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Install(ctx, stage); !errors.Is(err, ErrStale) {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		t.Fatal("invalid archive committed", entries, err)
	}
}

func TestContentStoreBaseline(t *testing.T) {
	ctx := context.Background()
	b, req, sources := fixture(t)
	recorded := map[string]string{"optional.adoc": "absent"}
	for name, raw := range sources {
		recorded[name] = hash(raw)
	}
	stage, err := StageBaselineInputs(ctx, t.TempDir(), b, req.BaseReceipt, strings.Repeat("c", 64), recorded, sources)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyStage(ctx, stage); !errors.Is(err, ErrInvalid) {
		t.Fatal("baseline accepted as candidate", err)
	}
	m, err := VerifyBaselineStage(ctx, stage)
	if err != nil || m.Proposal != "" || m.BaseReceipt != req.BaseReceipt {
		t.Fatal(m, err)
	}
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	s, err := OpenContentStore(dir, b.publication, b.edition)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Install(ctx, stage); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(stage.Directory); err != nil {
		t.Fatal(err)
	}
	m, restored, err := s.ReadInputs(ctx, stage.Digest)
	if err != nil || m.Proposal != "" || string(restored["chapters/a.adoc"]) != "before a" {
		t.Fatal(m, err)
	}
}
