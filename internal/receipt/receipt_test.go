package receipt

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestKeyDigestCoversEveryComponent(t *testing.T) {
	base := Key{Schema: 1, Check: "visual", Tool: "t", Programs: map[string]string{"pdftoppm": "1", "pdfinfo": "1"},
		Inputs: map[string]string{"reference": "a", "candidate": "b"}, Params: json.RawMessage(`{"B":1,"A":{"y":2,"x":1}}`)}
	d0, err := base.Digest()
	if err != nil {
		t.Fatal(err)
	}
	// Map and object key order does not matter.
	same := base
	same.Params = json.RawMessage(`{"A":{"x":1,"y":2},"B":1}`)
	if d, _ := same.Digest(); d != d0 {
		t.Fatal("parameter key order changed the digest")
	}
	for name, change := range map[string]func(k *Key){
		"schema":   func(k *Key) { k.Schema = 2 },
		"check":    func(k *Key) { k.Check = "pdf-compare" },
		"tool":     func(k *Key) { k.Tool = "u" },
		"program":  func(k *Key) { k.Programs = map[string]string{"pdftoppm": "2", "pdfinfo": "1"} },
		"input":    func(k *Key) { k.Inputs = map[string]string{"reference": "a", "candidate": "c"} },
		"role":     func(k *Key) { k.Inputs = map[string]string{"reference": "b", "candidate": "a"} },
		"params":   func(k *Key) { k.Params = json.RawMessage(`{"B":2,"A":{"y":2,"x":1}}`) },
		"number":   func(k *Key) { k.Params = json.RawMessage(`{"B":1.0,"A":{"y":2,"x":1}}`) },
		"no param": func(k *Key) { k.Params = json.RawMessage(`{"A":{"y":2,"x":1}}`) },
	} {
		k := base
		change(&k)
		if d, _ := k.Digest(); d == d0 {
			t.Fatalf("changing the %s did not change the digest", name)
		}
	}
}

func TestStoreVerifiesOnRead(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	k := Key{Schema: 1, Check: "c", Tool: "t", Programs: map[string]string{}, Inputs: map[string]string{"input": "x"}, Params: json.RawMessage(`{}`)}
	var got map[string]int
	if ok, err := s.Load(k, &got); ok || err != nil {
		t.Fatal(ok, err)
	}
	if err := s.Save(k, map[string]int{"pages": 3}); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.Load(k, &got); !ok || err != nil || got["pages"] != 3 {
		t.Fatal(ok, err, got)
	}
	d, _ := k.Digest()
	path := filepath.Join(dir, d+".json")
	b, _ := os.ReadFile(path)
	// A result changed after it was stored fails its digest.
	var f file
	_ = json.Unmarshal(b, &f)
	f.Result = json.RawMessage(`{"pages":4}`)
	tampered, _ := json.Marshal(f)
	if err := os.WriteFile(path, tampered, 0o644); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.Load(k, &got); ok || !errors.Is(err, ErrCorrupt) {
		t.Fatal("a tampered result was accepted", ok, err)
	}
	// A receipt stored under another key's name fails its key check.
	other := k
	other.Inputs = map[string]string{"input": "y"}
	if err := s.Save(other, map[string]int{"pages": 5}); err != nil {
		t.Fatal(err)
	}
	od, _ := other.Digest()
	ob, _ := os.ReadFile(filepath.Join(dir, od+".json"))
	if err := os.WriteFile(path, ob, 0o644); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.Load(k, &got); ok || !errors.Is(err, ErrCorrupt) {
		t.Fatal("a receipt for another key was accepted", ok, err)
	}
}
