package workspace

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolve(t *testing.T) {
	root, e := Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	if _, e = root.Resolve("", "../outside"); e == nil {
		t.Fatal("accepted escape")
	}
	if _, e = root.Resolve("", "book/ch.adoc"); e != nil {
		t.Fatal(e)
	}
	if e = os.Symlink(t.TempDir(), filepath.Join(string(root), "link")); e == nil {
		if _, e = root.Resolve("", "link/ch.adoc"); e == nil {
			t.Fatal("accepted symlink")
		}
	}
}
