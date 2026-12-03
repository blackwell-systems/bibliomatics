//go:build linux

package operations

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestMigrationStageInertAndExact(t *testing.T) {
	parent := t.TempDir()
	cfg := config(Parse)
	s, err := createStore(filepath.Join(parent, "source"), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	req := request("0123456789abcdef")
	j, _, err := s.Admit(req, req.InputSHA256)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.begin(j.ID, req.InputSHA256); err != nil {
		t.Fatal(err)
	}
	if _, err := s.finishDocument(j.ID, req.InputSHA256, "book.adoc", []string{"book.adoc"}, fixtureParserResult()); err != nil {
		t.Fatal(err)
	}
	ex, err := s.exportQuiescent()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(parent, "inert")
	if err := stageMigrationExport(cfg, dir, ex); err != nil {
		t.Fatal(err)
	}
	got, err := readMigrationStage(cfg, dir)
	if err != nil || !bytes.Equal(got.manifest, ex.manifest) || !bytes.Equal(got.state, ex.state) || !bytes.Equal(got.results[j.ID], ex.results[j.ID]) {
		t.Fatal("stage changed bytes", err)
	}
	if other, err := openStore(dir, cfg); err == nil {
		other.Close()
		t.Fatal("staging opened for execution")
	}
	if other, err := createStore(dir, cfg); err == nil {
		other.Close()
		t.Fatal("staging reinitialized")
	}
	if err := stageMigrationExport(cfg, dir, ex); err == nil {
		t.Fatal("stage overwritten")
	}
	replayed, replay, err := s.Admit(req, req.InputSHA256)
	if err != nil || !replay || replayed.ID != j.ID {
		t.Fatal("source authority changed", replayed, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "artifact-"+j.ID+".export"), []byte("corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := readMigrationStage(cfg, dir); err == nil {
		t.Fatal("corrupt stage accepted")
	}
}

func TestMigrationStageMissingManifestDenied(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "partial")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := writeMigrationFile(filepath.Join(dir, "generation.export"), []byte("partial")); err != nil {
		t.Fatal(err)
	}
	if _, err := readMigrationStage(config(Parse), dir); err == nil {
		t.Fatal("partial stage accepted")
	}
	if other, err := openStore(dir, config(Parse)); err == nil {
		other.Close()
		t.Fatal("partial stage opened for execution")
	}
}
