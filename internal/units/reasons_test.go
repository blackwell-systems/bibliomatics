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
