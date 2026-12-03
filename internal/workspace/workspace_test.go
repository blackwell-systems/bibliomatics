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

func TestPortablePaths(t *testing.T) {
	root, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"C:/secret", "C:relative", "dir\\file", "file:stream", "bad\x00name"} {
		if _, err := root.Resolve("", name); err == nil {
			t.Fatal("accepted ambiguous path", name)
		}
	}
	if _, err := root.Resolve(filepath.Join(string(root), ".."), filepath.Base(string(root))+"/book.adoc"); err == nil {
		t.Fatal("accepted outside base")
	}
}
