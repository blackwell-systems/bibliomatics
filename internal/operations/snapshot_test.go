package operations

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/blackwell-systems/technical-book-toolkit/internal/workspace"
)

func snapshotFixture(t *testing.T) (workspace.Root, workspace.Root) {
	t.Helper()
	root, err := workspace.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	parent, err := workspace.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(string(root), "chapters"), 0700); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]string{"book.adoc": "book", "chapters/a.adoc": "chapter", "secret": "not allowed"} {
		if err := os.WriteFile(filepath.Join(string(root), filepath.FromSlash(name)), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return root, parent
}

func TestInputSnapshot(t *testing.T) {
	root, parent := snapshotFixture(t)
	ctx := context.Background()
	limits := SnapshotLimits{Files: 2, FileBytes: 7, Bytes: 11}
	names := []string{"chapters/a.adoc", "book.adoc"}
	m, err := CaptureInputs(ctx, root, names, limits)
	if err != nil || m.Bytes != 11 || m.Files[0].Path != "book.adoc" {
		t.Fatal(m, err)
	}
	reversed, err := CaptureInputs(ctx, root, []string{"book.adoc", "chapters/a.adoc"}, limits)
	if err != nil || !reflect.DeepEqual(m, reversed) || m.Digest() != reversed.Digest() {
		t.Fatal(reversed, err)
	}
	stage, err := stageInputs(ctx, root, parent, names, limits, m.Digest())
	if err != nil {
		t.Fatal(err)
	}
	stagedRoot, err := workspace.Open(stage)
	if err != nil {
		t.Fatal(err)
	}
	got, err := CaptureInputs(ctx, stagedRoot, names, limits)
	if err != nil || got.Digest() != m.Digest() {
		t.Fatal(got, err)
	}
	if _, err := os.Stat(filepath.Join(stage, "secret")); !os.IsNotExist(err) {
		t.Fatal("undeclared file copied", err)
	}
	if err := os.WriteFile(filepath.Join(stage, "book.adoc"), []byte("edit"), 0600); err != nil {
		t.Fatal(err)
	}
	got, err = CaptureInputs(ctx, root, names, limits)
	if err != nil || got.Digest() != m.Digest() {
		t.Fatal("staged copy modified source", got, err)
	}
	if _, err := stageInputs(ctx, root, root, names, limits, m.Digest()); !errors.Is(err, ErrInvalid) {
		t.Fatal("accepted source as staging directory", err)
	}
	if err := os.WriteFile(filepath.Join(string(root), "book.adoc"), []byte("new!"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := stageInputs(ctx, root, parent, names, limits, m.Digest()); !errors.Is(err, ErrStale) {
		t.Fatal("accepted stale input identity", err)
	}
	entries, err := os.ReadDir(string(parent))
	if err != nil || len(entries) != 1 {
		t.Fatal("rejected request created staging data", entries, err)
	}
}

func TestSnapshotLimitsAndPaths(t *testing.T) {
	root, parent := snapshotFixture(t)
	ctx := context.Background()
	limits := SnapshotLimits{Files: 4, FileBytes: 7, Bytes: 11}
	for _, names := range [][]string{
		{"../secret"}, {"/book.adoc"}, {"chapters/../book.adoc"}, {"chapters\\a.adoc"},
		{"book.adoc", "book.adoc"}, {"book.adoc", "BOOK.adoc"}, {"chapters/a.adoc", "Chapters/b.adoc"},
		{"chapters", "chapters/a.adoc"}, {"CON.adoc"}, {"book.adoc."}, {".git/config"}, {"chapters"},
	} {
		if _, err := CaptureInputs(ctx, root, names, limits); !errors.Is(err, ErrInvalid) {
			t.Fatal(names, err)
		}
	}
	for _, lim := range []SnapshotLimits{
		{Files: 1, FileBytes: 7, Bytes: 11},
		{Files: 2, FileBytes: 6, Bytes: 11},
		{Files: 2, FileBytes: 7, Bytes: 10},
	} {
		if _, err := CaptureInputs(ctx, root, []string{"book.adoc", "chapters/a.adoc"}, lim); !errors.Is(err, ErrCapacity) {
			t.Fatal(lim, err)
		}
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := stageInputs(canceled, root, parent, []string{"book.adoc"}, limits, digest("a")); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(string(parent))
	if err != nil || len(entries) != 0 {
		t.Fatal(entries, err)
	}
}

func TestSnapshotSymlink(t *testing.T) {
	root, parent := snapshotFixture(t)
	if err := os.Symlink(filepath.Join(string(root), "secret"), filepath.Join(string(root), "alias")); err != nil {
		t.Skip("host does not permit creating symlinks")
	}
	limits := SnapshotLimits{Files: 2, FileBytes: 32, Bytes: 64}
	if _, err := CaptureInputs(context.Background(), root, []string{"alias"}, limits); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	if err := os.Symlink(string(parent), filepath.Join(string(root), "linked")); err != nil {
		t.Fatal(err)
	}
	if _, err := CaptureInputs(context.Background(), root, []string{"linked/file"}, limits); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
}

// A file can grow after its stat size is checked. The read limit must also
// prevent writing any bytes beyond the configured allowance.
type growingWriter struct {
	buf      bytes.Buffer
	filename string
	grown    bool
}

func (w *growingWriter) Write(p []byte) (int, error) {
	if !w.grown {
		w.grown = true
		f, err := os.OpenFile(w.filename, os.O_APPEND|os.O_WRONLY, 0600)
		if err != nil {
			return 0, err
		}
		_, err = f.WriteString("extra")
		closeErr := f.Close()
		if err != nil {
			return 0, err
		}
		if closeErr != nil {
			return 0, closeErr
		}
	}
	return w.buf.Write(p)
}

func TestSnapshotGrowthDuringCopy(t *testing.T) {
	root, _ := snapshotFixture(t)
	w := &growingWriter{filename: filepath.Join(string(root), "book.adoc")}
	if _, err := inputFile(context.Background(), root, "book.adoc", 4, w); !errors.Is(err, ErrCapacity) || w.buf.String() != "book" {
		t.Fatal("growing input exceeded copy allowance", w.buf.String(), err)
	}
}
