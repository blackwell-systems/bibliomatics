package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/blackwell-systems/bibliomatics/internal/operations"
)

const maxStudioJobBinding = 32 << 10

// Binding files are trusted operator configuration, never browser input.
// The publication root is inherited from the inspection launch, not JSON.
type studioJobBinding struct {
	SchemaVersion int      `json:"schema_version"`
	Store         string   `json:"store"`
	ImageID       string   `json:"image_id"`
	Entry         string   `json:"entry"`
	Inputs        []string `json:"inputs"`
}

func readStudioJobBinding(root, path string) (operations.OperatorConfig, error) {
	var cfg operations.OperatorConfig
	invalid := errors.New("invalid trusted Studio job binding")
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxStudioJobBinding {
		return cfg, invalid
	}
	file, err := os.Open(path)
	if err != nil {
		return cfg, invalid
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, maxStudioJobBinding+1))
	if err != nil || len(raw) > maxStudioJobBinding {
		return cfg, invalid
	}
	var b studioJobBinding
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&b); err != nil {
		return cfg, invalid
	}
	if err := d.Decode(new(any)); err != io.EOF || b.SchemaVersion != 1 ||
		!filepath.IsAbs(b.Store) || b.ImageID == "" || b.Entry == "" ||
		len(b.Inputs) == 0 || len(b.Inputs) > 1024 {
		return cfg, invalid
	}
	return operations.OperatorConfig{Root: root, Store: b.Store, ImageID: b.ImageID, Entry: b.Entry, Inputs: b.Inputs, AllowParse: true}, nil
}
