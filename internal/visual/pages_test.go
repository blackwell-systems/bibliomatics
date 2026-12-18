package visual

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestReadPages(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "pages.json")
	if err := os.WriteFile(file, []byte(`{"scope": "targeted", "pages": [9, 3, 3, 4]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	empty := filepath.Join(dir, "empty.json")
	if err := os.WriteFile(empty, []byte(`{"pages": []}`), 0o644); err != nil {
		t.Fatal(err)
	}
	for spec, want := range map[string][]int{"5-7,2,6": {2, 5, 6, 7}, "40": {40}, file: {3, 4, 9}} {
		got, err := ReadPages(spec)
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("%s: %v %v, want %v", spec, got, err, want)
		}
	}
	if got, err := ReadPages(empty); err != nil || len(got) != 0 {
		t.Errorf("empty selection: %v %v", got, err)
	}
	bad := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(bad, []byte(`{"page": [1]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, spec := range []string{"", "0", "3-1", "a", "2,,3", "-4", bad} {
		if got, err := ReadPages(spec); err == nil {
			t.Errorf("%q accepted: %v", spec, got)
		}
	}
}
