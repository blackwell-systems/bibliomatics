//go:build linux

package operations

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestQuiescentMigrationExport(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "jobs")
	cfg := config(Parse)
	s, err := createStore(dir, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	req := request("0123456789abcdef")
	j, _, err := s.Admit(req, req.InputSHA256)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.exportQuiescent(); !errors.Is(err, ErrConflict) {
		t.Fatal("queued job exported", err)
	}
	if _, err := s.begin(j.ID, req.InputSHA256); err != nil {
		t.Fatal(err)
	}
	if _, err := s.exportQuiescent(); !errors.Is(err, ErrConflict) {
		t.Fatal("running job exported", err)
	}
	if _, err := s.finishDocument(j.ID, req.InputSHA256, "book.adoc", []string{"book.adoc"}, fixtureParserResult()); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "state.json")
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	out, err := s.exportQuiescent()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(raw, out.state) || len(out.results) != 1 {
		t.Fatal("state or result changed")
	}
	again, err := s.exportQuiescent()
	if err != nil || !bytes.Equal(out.manifest, again.manifest) {
		t.Fatal("noncanonical repeat export", err)
	}
	after, err := os.Stat(path)
	if err != nil || !os.SameFile(before, after) {
		t.Fatal("source inode changed", err)
	}
	var m migrationManifest
	if err := json.Unmarshal(out.manifest, &m); err != nil {
		t.Fatal(err)
	}
	m.Results = append(m.Results, m.Results[0])
	duplicate := out
	duplicate.manifest, err = json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if err := validateMigrationExport(cfg, duplicate); err == nil {
		t.Fatal("duplicate entry accepted")
	}
	changed := config(Parse)
	changed.Registrations[0].PlanSHA256 = digest("f")
	if err := validateMigrationExport(changed, out); err == nil {
		t.Fatal("configuration change accepted")
	}
	out.results[j.ID][0] ^= 1
	if err := validateMigrationExport(cfg, out); err == nil {
		t.Fatal("corrupt result accepted")
	}
	if err := os.Mkdir(filepath.Join(dir, "work-"+j.ID), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := s.exportQuiescent(); !errors.Is(err, ErrQuarantined) {
		t.Fatal("unaccounted scratch exported", err)
	}
}
