package policy

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestProfiles(t *testing.T) {
	for _, c := range []Config{
		{Profile: "strict"},
		{SchemaVersion: 2},
		{Rules: map[string]Severity{"proes": Off}},
		{Rules: map[string]Severity{"integrity": Warning}},
	} {
		if _, err := New(c); err == nil {
			t.Fatalf("accepted %+v", c)
		}
	}
	p, err := New(Config{})
	if err != nil || p.Name != "strict-v1" {
		t.Fatal(p, err)
	}
	if p.ValidateRequired(nil) == nil {
		t.Fatal("strict profile accepted missing registries")
	}
	p, err = New(Config{Profile: "compatibility-v1"})
	if err != nil || p.Rules["prose"] != Warning || p.Rules["concepts"] != Off {
		t.Fatal(p, err)
	}
}

func TestRatchet(t *testing.T) {
	p, _ := New(Config{Profile: "compatibility-v1"})
	a := Diagnostic{Rule: "prose", Where: "ch.adoc:7", Message: "em dash", Anchor: "section", Source: "same text"}
	b := a
	b.Where = "ch.adoc:30"
	if a.Fingerprint() != b.Fingerprint() {
		t.Fatal("line changes identity")
	}
	baseline := &Baseline{1, p.Name, p.Signature, map[string]int{a.Fingerprint(): 1}}
	different := a
	different.Source = "new text"
	for _, tc := range []struct {
		ds   []Diagnostic
		want int
	}{
		{[]Diagnostic{b}, 0}, {[]Diagnostic{a, b}, 1}, {nil, 1}, {[]Diagnostic{a, different}, 1},
	} {
		r, err := Evaluate(p, tc.ds, baseline)
		if err != nil || r.Blocking != tc.want {
			t.Fatalf("%+v: %+v %v", tc, r, err)
		}
	}
	h := Diagnostic{Rule: "integrity", Severity: Off, Where: "book:1", Message: "missing"}
	baseline.Counts = map[string]int{h.Fingerprint(): 1}
	r, err := Evaluate(p, []Diagnostic{h}, baseline)
	if err != nil || r.Blocking != 2 {
		t.Fatal(r, err)
	}
}

func TestBaseline(t *testing.T) {
	p, _ := New(Config{Profile: "compatibility-v1"})
	d := Diagnostic{Rule: "prose", Where: "book:1", Message: "forbidden"}
	path := filepath.Join(t.TempDir(), "baseline.json")
	if err := WriteBaseline(path, p, []Diagnostic{d}); err != nil {
		t.Fatal(err)
	}
	b, err := ReadBaseline(path, p)
	if err != nil || b.Counts[d.Fingerprint()] != 1 {
		t.Fatal(b, err)
	}
	if err := WriteBaseline(path, p, []Diagnostic{d}); !errors.Is(err, os.ErrExist) {
		t.Fatal(err)
	}
	q, _ := New(Config{})
	if _, err := ReadBaseline(path, q); err == nil {
		t.Fatal("accepted mismatched policy")
	}
	if err := WriteBaseline(path+".bad", p, []Diagnostic{{Rule: "integrity"}}); err == nil {
		t.Fatal("accepted hard debt")
	}
}
