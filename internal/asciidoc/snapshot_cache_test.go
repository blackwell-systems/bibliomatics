package asciidoc

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/blackwell-systems/bibliomatics/internal/document"
	"github.com/blackwell-systems/bibliomatics/internal/workspace"
)

const testImage = "sha256:" + "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

// brokenImage makes the fake parser fail.
var brokenImage = "sha256:" + strings.Repeat("e", 64)

// fakeParser models the extractor's include and image semantics for a tiny
// line format: include::P[] (required), include::P[opts=optional] and
// image::P[]. Every other nonblank line becomes a paragraph.
type fakeParser struct {
	mu     sync.Mutex
	runs   int
	during func()
}

func (f *fakeParser) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.runs
}

func (f *fakeParser) run(_ context.Context, root workspace.Root, entry, image string, attributes []string) ([]byte, error) {
	f.mu.Lock()
	f.runs++
	during := f.during
	f.mu.Unlock()
	if image == brokenImage {
		return nil, os.ErrInvalid
	}
	d := map[string]any{"schema_version": 1, "format": "asciidoc", "entry": entry,
		"parser": map[string]string{"name": "asciidoctor", "version": "2.0.23"}, "anchors": []string{}, "inline": []any{}}
	nodes := []map[string]any{{"kind": "document", "path": entry, "attributes": map[string]any{"attributes": strings.Join(attributes, ";")}}}
	includes, missing, events := []string{}, []string{}, []map[string]any{}
	var visit func(name string) error
	visit = func(name string) error {
		b, err := os.ReadFile(filepath.Join(string(root), name))
		if err != nil {
			return err
		}
		for i, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
			switch {
			case strings.HasPrefix(line, "include::"):
				target, spec, _ := strings.Cut(strings.TrimPrefix(line, "include::"), "[")
				event := map[string]any{"path": target, "from_path": name, "from_line": i + 1, "selection": map[string]any{}}
				if _, err := os.Stat(filepath.Join(string(root), target)); err == nil {
					event["state"] = "present"
					includes = append(includes, target)
					if err := visit(target); err != nil {
						return err
					}
				} else if strings.Contains(spec, "optional") {
					event["state"] = "missing_optional"
					missing = append(missing, target)
				} else {
					event["state"] = "missing_required"
				}
				events = append(events, event)
			case strings.HasPrefix(line, "image::"):
				target, _, _ := strings.Cut(strings.TrimPrefix(line, "image::"), "[")
				nodes = append(nodes, map[string]any{"kind": "image", "path": name, "line": i + 1, "parent": 0,
					"attributes": map[string]any{"target": target, "alt": "x"}})
			case line != "":
				nodes = append(nodes, map[string]any{"kind": "paragraph", "path": name, "line": i + 1, "parent": 0,
					"attributes": map[string]any{"prose_source": line}})
			}
		}
		return nil
	}
	if err := visit(entry); err != nil {
		return nil, err
	}
	if during != nil {
		during()
	}
	d["nodes"], d["includes"], d["missing_optional_includes"], d["include_events"] = nodes, includes, missing, events
	return json.MarshalIndent(d, "", "  ")
}

type fixture struct {
	t      *testing.T
	root   string
	dir    string
	parser *fakeParser
	image  string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{t: t, root: t.TempDir(), dir: filepath.Join(t.TempDir(), "snapshots"), parser: &fakeParser{}, image: testImage}
	f.write("book.adoc", "= Book\ninclude::chapter.adoc[]\ninclude::extra.adoc[opts=optional]\nimage::fig.svg[]\nClosing.\n")
	f.write("chapter.adoc", "Chapter text.\n")
	f.write("fig.svg", "<svg/>\n")
	return f
}

// write creates a file whose modification time is safely before any parse.
func (f *fixture) write(name, content string) {
	f.t.Helper()
	p := filepath.Join(f.root, name)
	if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0600); err != nil {
		f.t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(p, old, old); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) cache(policy SnapshotPolicy) *SnapshotCache {
	f.t.Helper()
	c, err := NewSnapshotCache(f.dir, policy)
	if err != nil {
		f.t.Fatal(err)
	}
	c.inspect = func(context.Context, string) (string, error) { return f.image, nil }
	c.run = f.parser.run
	return c
}

func (f *fixture) parse(policy SnapshotPolicy, attributes ...string) (document.Document, SnapshotUse, error) {
	return f.cache(policy).Parse(context.Background(), f.root, "book.adoc", "parser:local", attributes)
}

func (f *fixture) record() string {
	f.t.Helper()
	matches, err := filepath.Glob(filepath.Join(f.dir, "*"+snapshotRecordExt))
	if err != nil || len(matches) != 1 {
		f.t.Fatalf("want one stored record, got %v %v", matches, err)
	}
	return matches[0]
}

func TestSnapshotReuseMatchesFreshParse(t *testing.T) {
	f := newFixture(t)
	fresh, use, err := f.parse(ParseOnMiss, "edition=print")
	if err != nil || use.Source != SourceParsed || !use.Stored || use.Reason != "no stored snapshot" {
		t.Fatalf("%+v %v", use, err)
	}
	for _, policy := range []SnapshotPolicy{ParseOnMiss, RequireStored} {
		again, reuse, err := f.parse(policy, "edition=print")
		if err != nil || reuse.Source != SourceReused || reuse.SnapshotSHA256 != use.SnapshotSHA256 || reuse.BindingSHA256 != use.BindingSHA256 {
			t.Fatalf("%s: %+v %v", policy, reuse, err)
		}
		if !reflect.DeepEqual(again, fresh) || again.DecodedBytes() != fresh.DecodedBytes() {
			t.Fatalf("%s: reused snapshot differs from the fresh parse", policy)
		}
	}
	if f.parser.count() != 1 {
		t.Fatalf("parser ran %d times", f.parser.count())
	}
	// The stored bytes are the parser's output, decoded exactly as Parse does.
	raw, err := f.parser.run(context.Background(), workspace.Root(mustOpen(t, f.root)), "book.adoc", testImage, []string{"edition=print"})
	if err != nil {
		t.Fatal(err)
	}
	direct, err := decodeSnapshot(raw, "book.adoc")
	if err != nil || !reflect.DeepEqual(direct, fresh) {
		t.Fatalf("fresh decode differs: %v", err)
	}
}

func mustOpen(t *testing.T, root string) workspace.Root {
	t.Helper()
	r, err := workspace.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestSnapshotInvalidation(t *testing.T) {
	cases := []struct {
		name   string
		change func(f *fixture)
		attrs  []string
		reason string
	}{
		{"entry edit", func(f *fixture) { f.write("book.adoc", "= Book\ninclude::chapter.adoc[]\nChanged.\n") }, nil, "input book.adoc changed"},
		{"included file edit", func(f *fixture) { f.write("chapter.adoc", "Edited chapter.\n") }, nil, "input chapter.adoc changed"},
		{"optional include created", func(f *fixture) { f.write("extra.adoc", "Extra.\n") }, nil, "input extra.adoc now exists"},
		{"optional include removed", func(f *fixture) { os.Remove(filepath.Join(f.root, "extra.adoc")) }, nil, "input extra.adoc was removed"},
		{"included file removed", func(f *fixture) { os.Remove(filepath.Join(f.root, "chapter.adoc")) }, nil, "input chapter.adoc was removed"},
		{"image edited", func(f *fixture) { f.write("fig.svg", "<svg><g/></svg>\n") }, nil, "input fig.svg changed"},
		{"image removed", func(f *fixture) { os.Remove(filepath.Join(f.root, "fig.svg")) }, nil, "input fig.svg was removed"},
		{"attribute change", func(*fixture) {}, []string{"edition=screen"}, "no stored snapshot"},
		{"attribute order", func(*fixture) {}, []string{"b=2", "a=1"}, "no stored snapshot"},
		{"parser image change", func(f *fixture) { f.image = "sha256:" + strings.Repeat("f", 64) }, nil, "no stored snapshot"},
		{"included file replaced by symlink", func(f *fixture) {
			p := filepath.Join(f.root, "chapter.adoc")
			os.Remove(p)
			if err := os.Symlink(filepath.Join(f.root, "fig.svg"), p); err != nil {
				f.t.Skip("symlinks unavailable")
			}
		}, nil, "input chapter.adoc cannot be checked"},
		{"corrupted snapshot", func(f *fixture) {
			p := f.record()
			b, _ := os.ReadFile(p)
			b[len(b)-3] ^= 1
			os.WriteFile(p, b, 0600)
		}, nil, "stored snapshot bytes damaged"},
		{"truncated snapshot", func(f *fixture) {
			p := f.record()
			b, _ := os.ReadFile(p)
			os.WriteFile(p, b[:len(b)/2], 0600)
		}, nil, "stored snapshot"},
		{"truncated record line", func(f *fixture) {
			p := f.record()
			b, _ := os.ReadFile(p)
			os.WriteFile(p, b[:bytes.IndexByte(b, '\n')/2], 0600)
		}, nil, "stored snapshot record damaged"},
		{"edited input list", func(f *fixture) {
			p := f.record()
			b, _ := os.ReadFile(p)
			head, raw, _ := bytes.Cut(b, []byte{'\n'})
			var rec snapshotRecord
			json.Unmarshal(head, &rec)
			delete(rec.Inputs, "fig.svg")
			head, _ = json.Marshal(rec)
			os.WriteFile(p, append(append(head, '\n'), raw...), 0600)
		}, nil, "stored input list does not match the snapshot"},
		{"forged absent input", func(f *fixture) {
			p := f.record()
			b, _ := os.ReadFile(p)
			head, raw, _ := bytes.Cut(b, []byte{'\n'})
			var rec snapshotRecord
			json.Unmarshal(head, &rec)
			rec.Inputs["chapter.adoc"] = absentInput
			head, _ = json.Marshal(rec)
			os.WriteFile(p, append(append(head, '\n'), raw...), 0600)
		}, nil, "stored input list does not match the snapshot"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.t = t
			if tc.name == "optional include removed" {
				f.write("extra.adoc", "Extra.\n")
			}
			if _, use, err := f.parse(ParseOnMiss); err != nil || !use.Stored {
				t.Fatalf("%+v %v", use, err)
			}
			tc.change(f)
			_, use, err := f.parse(RequireStored, tc.attrs...)
			if err == nil || use.Source != SourceUnavailable || !strings.Contains(use.Reason, tc.reason) {
				t.Fatalf("require: %+v %v; want reason %q", use, err, tc.reason)
			}
			if f.parser.count() != 1 {
				t.Fatal("require policy parsed")
			}
			if strings.Contains(tc.name, "symlink") {
				// The real extractor rejects symlinked includes. Whatever the
				// parser does, an unsafe input is never bound to a record.
				if _, use, err := f.parse(ParseOnMiss, tc.attrs...); err == nil && use.Stored {
					t.Fatalf("stored a snapshot bound through a symlink: %+v", use)
				}
				return
			}
			_, use, err = f.parse(ParseOnMiss, tc.attrs...)
			if err != nil || use.Source != SourceParsed || f.parser.count() != 2 {
				t.Fatalf("parse-on-miss: %+v %v", use, err)
			}
			if _, use, err = f.parse(RequireStored, tc.attrs...); err != nil || use.Source != SourceReused {
				t.Fatalf("new snapshot not reusable: %+v %v", use, err)
			}
		})
	}
}

func TestSnapshotRecordBoundToRootEntryAndToolkit(t *testing.T) {
	a, b := newFixture(t), newFixture(t)
	b.dir = a.dir
	if _, _, err := a.parse(ParseOnMiss); err != nil {
		t.Fatal(err)
	}
	// Identical bytes in another checkout do not reuse a record: the root is bound.
	if _, use, err := b.parse(RequireStored); err == nil || use.Reason != "no stored snapshot" {
		t.Fatalf("%+v %v", use, err)
	}
	// A record copied under another root's key is rejected by its own key.
	c := b.cache(RequireStored)
	root := mustOpen(t, b.root)
	key := SnapshotKey{Format: SnapshotFormat, Root: string(root), Entry: "book.adoc", Attributes: []string{},
		ImageID: testImage, Extractor: ExtractorSHA256(), DocumentSchema: 1, Toolkit: c.toolkit}
	name, _ := keyName(key)
	data, _ := os.ReadFile(a.record())
	if err := os.WriteFile(filepath.Join(a.dir, name+snapshotRecordExt), data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, use, err := c.Parse(context.Background(), b.root, "book.adoc", "parser:local", nil); err == nil || !strings.Contains(use.Reason, "different root, entry") {
		t.Fatalf("%+v %v", use, err)
	}
	// Another entry in the same root has its own key.
	a.write("other.adoc", "= Other\n")
	if _, use, err := a.cache(RequireStored).Parse(context.Background(), a.root, "other.adoc", "parser:local", nil); err == nil || use.Reason != "no stored snapshot" {
		t.Fatalf("%+v %v", use, err)
	}
	// A different toolkit build or extractor never reuses the record.
	d := a.cache(RequireStored)
	d.toolkit = "other build"
	if _, use, err := d.Parse(context.Background(), a.root, "book.adoc", "parser:local", nil); err == nil || use.Reason != "no stored snapshot" {
		t.Fatalf("toolkit: %+v %v", use, err)
	}
	e := a.cache(RequireStored)
	e.extractor = strings.Repeat("1", 64)
	if _, use, err := e.Parse(context.Background(), a.root, "book.adoc", "parser:local", nil); err == nil || use.Reason != "no stored snapshot" {
		t.Fatalf("extractor: %+v %v", use, err)
	}
}

func TestSnapshotNotStoredWhenBindingIsUnreliable(t *testing.T) {
	t.Run("time-dependent attribute", func(t *testing.T) {
		f := newFixture(t)
		f.write("chapter.adoc", "Built {localdate}.\n")
		_, use, err := f.parse(ParseOnMiss)
		if err != nil || use.Stored || !strings.Contains(use.Reason, "time-dependent") {
			t.Fatalf("%+v %v", use, err)
		}
		if _, _, err = f.parse(RequireStored); err == nil {
			t.Fatal("reused a time-dependent snapshot")
		}
	})
	t.Run("ordinary code and conditionals are stored", func(t *testing.T) {
		f := newFixture(t)
		f.write("book.adoc", "= Book\n:doctype: book\nifdef::localdate[]\ninclude::chapter.adoc[]\n")
		f.write("chapter.adoc", "std::localtime(&now); f(docTime, localYear)\n")
		if _, use, err := f.parse(ParseOnMiss); err != nil || !use.Stored {
			t.Fatalf("%+v %v", use, err)
		}
	})
	t.Run("time-dependent attribute in any case", func(t *testing.T) {
		f := newFixture(t)
		f.write("chapter.adoc", "Year {DocYear}.\n")
		if _, use, err := f.parse(ParseOnMiss); err != nil || use.Stored {
			t.Fatalf("%+v %v", use, err)
		}
	})
	t.Run("time-dependent attribute argument", func(t *testing.T) {
		f := newFixture(t)
		if _, use, err := f.parse(ParseOnMiss, "revdate={docdate}"); err != nil || use.Stored {
			t.Fatalf("%+v %v", use, err)
		}
	})
	t.Run("input edited during parse", func(t *testing.T) {
		f := newFixture(t)
		f.parser.during = func() {
			os.WriteFile(filepath.Join(f.root, "chapter.adoc"), []byte("Saved mid-parse.\n"), 0600)
		}
		_, use, err := f.parse(ParseOnMiss)
		if err != nil || use.Stored || !strings.Contains(use.Reason, "modified during or just before") {
			t.Fatalf("%+v %v", use, err)
		}
	})
	t.Run("input recreated during parse", func(t *testing.T) {
		f := newFixture(t)
		f.parser.during = func() { os.Remove(filepath.Join(f.root, "chapter.adoc")) }
		if _, use, err := f.parse(ParseOnMiss); err != nil || use.Stored || !strings.Contains(use.Reason, "changed during the parse") {
			t.Fatalf("%+v %v", use, err)
		}
	})
	t.Run("parser failure stores nothing", func(t *testing.T) {
		f := newFixture(t)
		f.image = brokenImage
		if _, _, err := f.parse(ParseOnMiss); err == nil {
			t.Fatal("expected parser failure")
		}
		if m, _ := filepath.Glob(filepath.Join(f.dir, "*")); len(m) != 0 {
			t.Fatalf("stored after failure: %v", m)
		}
	})
}

func TestSnapshotConcurrentWriters(t *testing.T) {
	f := newFixture(t)
	var wg sync.WaitGroup
	docs := make([]document.Document, 8)
	errs := make([]error, 8)
	for i := range docs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			docs[i], _, errs[i] = f.parse(ParseOnMiss)
		}(i)
	}
	wg.Wait()
	for i := range docs {
		if errs[i] != nil || !reflect.DeepEqual(docs[i], docs[0]) {
			t.Fatalf("writer %d: %v", i, errs[i])
		}
	}
	if _, use, err := f.parse(RequireStored); err != nil || use.Source != SourceReused {
		t.Fatalf("%+v %v", use, err)
	}
	if m, _ := filepath.Glob(filepath.Join(f.dir, ".tmp-*")); len(m) != 0 {
		t.Fatalf("temporary records left: %v", m)
	}
}

func TestNewSnapshotCacheRequiresExplicitPolicy(t *testing.T) {
	dir := t.TempDir()
	for _, policy := range []SnapshotPolicy{"", "reuse", "PARSE-ON-MISS"} {
		if _, err := NewSnapshotCache(dir, policy); err == nil {
			t.Fatalf("accepted policy %q", policy)
		}
	}
	file := filepath.Join(dir, "file")
	os.WriteFile(file, nil, 0600)
	if _, err := NewSnapshotCache(file, ParseOnMiss); err == nil {
		t.Fatal("accepted a file as the cache directory")
	}
	if _, err := NewSnapshotCache("", ParseOnMiss); err == nil {
		t.Fatal("accepted an empty directory")
	}
}

func TestSnapshotInputsRejectsConflicts(t *testing.T) {
	d := document.Document{Entry: "book.adoc", Includes: []string{"a.adoc"}, MissingOptional: []string{"a.adoc"}}
	if _, err := snapshotInputs(d); err == nil {
		t.Fatal("accepted an input both consumed and missing")
	}
	d = document.Document{Entry: "book.adoc", Includes: []string{"../x.adoc"}}
	if _, err := snapshotInputs(d); err == nil {
		t.Fatal("accepted an escaping input")
	}
}
