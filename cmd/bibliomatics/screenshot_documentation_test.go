package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// Before the first import, the directory contains only its instructions.
// After import, require a complete manifest and verify the exact PNG bytes.
func TestDocumentationScreenshotProvenance(t *testing.T) {
	dir := filepath.Join("..", "..", "assets", "screenshots")
	manifest, err := os.ReadFile(filepath.Join(dir, "provenance.json"))
	images, globErr := filepath.Glob(filepath.Join(dir, "*.png"))
	if globErr != nil {
		t.Fatal(globErr)
	}
	if os.IsNotExist(err) && len(images) == 0 {
		t.Skip("repository screenshot import not yet performed")
	}
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		SchemaVersion int    `json:"schema_version"`
		Repository    string `json:"repository"`
		RunID         uint64 `json:"run_id"`
		Commit        string `json:"commit"`
		Fixture       string `json:"fixture"`
		Captures      []struct {
			File   string `json:"file"`
			Bytes  int    `json:"bytes"`
			SHA256 string `json:"sha256"`
			Width  int    `json:"width"`
			Height int    `json:"height"`
		} `json:"captures"`
	}
	if err := json.Unmarshal(manifest, &m); err != nil {
		t.Fatal(err)
	}
	if m.SchemaVersion != 1 || m.Repository != "blackwell-systems/bibliomatics" || m.RunID == 0 ||
		!regexp.MustCompile(`^[0-9a-f]{40}$`).MatchString(m.Commit) || m.Fixture != "examples/acceptance" {
		t.Fatal("invalid screenshot provenance identity")
	}
	want := map[string]bool{
		"studio-overview.png": true, "studio-readiness.png": true, "studio-editions.png": true,
		"studio-concepts.png": true, "studio-coverage.png": true, "studio-impact.png": true,
	}
	if len(images) != len(want) || len(m.Captures) != len(want) {
		t.Fatal("incomplete screenshot set")
	}
	for _, record := range m.Captures {
		if !want[record.File] || record.Bytes <= 0 || record.Bytes > 8<<20 || record.Width != 1280 || record.Height != 900 {
			t.Fatalf("unexpected capture record: %+v", record)
		}
		delete(want, record.File)
		path := filepath.Join(dir, record.File)
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() || info.Size() != int64(record.Bytes) {
			t.Fatalf("unexpected capture file: %s: %v", path, err)
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(raw)
		if hex.EncodeToString(sum[:]) != record.SHA256 {
			t.Fatalf("capture digest mismatch: %s", record.File)
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(raw))
		if err != nil || cfg.Width != record.Width || cfg.Height != record.Height {
			t.Fatalf("invalid capture dimensions: %s: %v", record.File, err)
		}
		if _, err := png.Decode(bytes.NewReader(raw)); err != nil {
			t.Fatalf("invalid capture image: %s: %v", record.File, err)
		}
	}
}
