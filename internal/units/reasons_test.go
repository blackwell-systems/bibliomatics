package units

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestRenderReasons(t *testing.T) {
	prior := &buildState{SchemaVersion: 1, Identity: "t1", Inputs: "i1", Units: map[string]unitDigests{
		"u0": {Source: "s0", Printed: "p0"}, "u1": {Source: "s1", Printed: "p1"}}}
	current := func(identity, inputs string, units map[string]unitDigests) *buildState {
		return &buildState{SchemaVersion: 1, Identity: identity, Inputs: inputs, Units: units}
	}
	same := map[string]unitDigests{"u0": {Source: "s0", Printed: "p0"}, "u1": {Source: "s1", Printed: "p1"}, "u2": {Source: "s2", Printed: "p2"}}
	for _, c := range []struct {
		name  string
		prior *buildState
		now   *buildState
		unit  string
		want  []string
	}{
		{"first build", nil, current("t1", "i1", same), "u0", []string{"no previous build"}},
		{"new unit", prior, current("t1", "i1", same), "u2", []string{"new unit"}},
		{"unexplained", prior, current("t1", "i1", same), "u0", nil},
		{"toolchain and inputs", prior, current("t2", "i2", same), "u1", []string{"toolchain", "shared inputs"}},
		{"content wins over page numbers", prior, current("t1", "i1", map[string]unitDigests{"u0": {Source: "x", Printed: "y"}}), "u0", []string{"content"}},
		{"page numbers only", prior, current("t1", "i1", map[string]unitDigests{"u0": {Source: "s0", Printed: "y"}}), "u0", []string{"page numbers"}},
	} {
		if got := renderReasons(c.prior, c.now, c.unit); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

func TestBuildStateRoundTripAndInputs(t *testing.T) {
	dir := t.TempDir()
	if readState(dir) != nil {
		t.Fatal("state without a file")
	}
	for name, text := range map[string]string{"a.css": "a", "b.svg": "b"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	one, err := inputsSHA(dir, []string{"b.svg", "a.css"})
	if err != nil {
		t.Fatal(err)
	}
	two, _ := inputsSHA(dir, []string{"a.css", "b.svg"})
	if one != two {
		t.Fatal("inputs digest depends on order")
	}
	if err := os.WriteFile(filepath.Join(dir, "a.css"), []byte("changed"), 0o600); err != nil {
		t.Fatal(err)
	}
	if three, _ := inputsSHA(dir, []string{"a.css", "b.svg"}); three == one {
		t.Fatal("inputs digest ignores content")
	}
	want := &buildState{SchemaVersion: 1, Identity: "t", Inputs: one, Units: map[string]unitDigests{"u": {Source: "s", Printed: "p"}}}
	if err := writeState(dir, want); err != nil {
		t.Fatal(err)
	}
	if got := readState(dir); !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v", got)
	}
	if err := os.WriteFile(filepath.Join(dir, stateFile), []byte(`{"schema_version": 2}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if readState(dir) != nil {
		t.Fatal("accepted an unknown state schema")
	}
}

func TestFolioChunkPageSelectors(t *testing.T) {
	for css, want := range map[string]bool{
		"@page { @bottom-center { content: counter(page); } }":    false,
		"@page :left { margin: 1in; } @page :blank { }":           false,
		"@page :first { @bottom-center { content: none; } }":      true,
		"@page chapter:nth(1) { @top-center { content: none; } }": true,
	} {
		if got := pageSelectors.MatchString(css); got != want {
			t.Errorf("%q: %v", css, got)
		}
	}
	if sheetChunk%2 != 0 {
		t.Fatal("folio chunks must start on a recto")
	}
}

func TestPruneCacheKeepsUsedRenders(t *testing.T) {
	dir := t.TempDir()
	files := []string{
		"unit-1-0123456789abcdef.pdf", "unit-1-0123456789abcdef.pdf.cache.json",
		"unit-1-fedcba9876543210.pdf", "unit-1-fedcba9876543210.pdf.cache.json", "unit-1-fedcba9876543210.pdf.cache.lock",
		"probe-0-0123456789abcdef.pdf", "folios-128-x2-0123456789abcdef.pdf", "unit-3.pdf",
		stateFile, "notes.txt",
	}
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(dir, f), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	removed, err := pruneCache(dir, map[string]bool{"unit-1-0123456789abcdef.pdf": true, "folios-128-x2-0123456789abcdef.pdf": true})
	if err != nil || removed != 3 {
		t.Fatal(removed, err)
	}
	var left []string
	for _, e := range mustReadDir(t, dir) {
		left = append(left, e)
	}
	want := []string{"folios-128-x2-0123456789abcdef.pdf", "notes.txt", "unit-1-0123456789abcdef.pdf", "unit-1-0123456789abcdef.pdf.cache.json", stateFile}
	if !reflect.DeepEqual(left, want) {
		t.Fatalf("%v", left)
	}
}

func mustReadDir(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}
