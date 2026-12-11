package validation

import (
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/blackwell-systems/bibliomatics/internal/config"
	"github.com/blackwell-systems/bibliomatics/internal/document"
	"github.com/blackwell-systems/bibliomatics/internal/execution"
	"github.com/blackwell-systems/bibliomatics/internal/workspace"
)

// mapFS serves a fixed set of files.
type mapFS map[string]string

func (m mapFS) Digest(p string) (string, bool) {
	v, ok := m[p]
	return v, ok
}
func (m mapFS) Read(p string) ([]byte, bool) {
	v, ok := m[p]
	return []byte(v), ok
}
func (m mapFS) Glob(pattern string) []string {
	out := []string{}
	for p := range m {
		if ok, _ := pathMatch(pattern, p); ok {
			out = append(out, p)
		}
	}
	sortStrings(out)
	return out
}
func (m mapFS) Walk(dir string) []string {
	out := []string{}
	for p := range m {
		if strings.HasPrefix(p, dir+"/") {
			out = append(out, p)
		}
	}
	sortStrings(out)
	return out
}
func (m mapFS) List(dir string) []string {
	out := []string{}
	for p := range m {
		if strings.HasPrefix(p, dir+"/") && !strings.Contains(p[len(dir)+1:], "/") {
			out = append(out, p)
		}
	}
	sortStrings(out)
	return out
}

func depDoc() document.Document {
	l := func(n int) *int { return &n }
	return document.Document{SchemaVersion: 1, Format: "asciidoc", Entry: "book/book.adoc", Nodes: []document.Node{
		{Kind: "document", Path: "book/book.adoc", Line: l(1)},
		{Kind: "paragraph", Path: "book/book.adoc", Line: l(2), Parent: ptr(0), Attributes: map[string]any{"prose_source": "Preamble."}},
		{Kind: "section", ID: "sec-code", Title: "Code", Path: "book/ch.adoc", Line: l(1), Parent: ptr(0), Attributes: map[string]any{"level": 1}},
		{Kind: "listing", Path: "book/ch.adoc", Line: l(4), Parent: ptr(2), Attributes: map[string]any{"source": "x"}},
		{Kind: "section", ID: "sec-figure", Title: "Figure", Path: "book/ch.adoc", Line: l(10), Parent: ptr(0), Attributes: map[string]any{"level": 1}},
		{Kind: "image", Path: "book/ch.adoc", Line: l(12), Parent: ptr(4), Attributes: map[string]any{"target": "generated/flow-light.svg", "imagesdir": "diagrams"}},
		{Kind: "image", Path: "book/ch.adoc", Line: l(14), Parent: ptr(4), Attributes: map[string]any{"target": "photo.png", "imagesdir": "img"}},
	}, IncludeEvents: []document.IncludeEvent{
		{Path: "book/ch.adoc", FromPath: "book/book.adoc", FromLine: l(3), State: "present"},
		{Path: "examples/widget/main.go", FromPath: "book/ch.adoc", FromLine: l(5), State: "present"},
		{Path: "examples/loose.go", FromPath: "book/ch.adoc", FromLine: l(11), State: "present"},
		{Path: "examples/early.go", FromPath: "book/book.adoc", FromLine: l(2), State: "present"},
		{Path: "examples/absent.go", FromPath: "book/ch.adoc", FromLine: l(6), State: "missing_optional"},
	}}
}

func paths(deps []Dependency) string {
	out := []string{}
	for _, d := range deps {
		out = append(out, d.Path)
	}
	return strings.Join(out, ",")
}

func TestSectionDependencies(t *testing.T) {
	fs := mapFS{
		"examples/widget/main.go": "a", "examples/widget/main_test.go": "b", "examples/widget/stdout.txt": "c", "examples/loose.go": "d",
		"book/diagrams/flow.svg.tmpl": "e", "book/style/light.css": "f", "book/style/dark.css": "g", "tools/gen.go": "h", "book/img/photo.png": "i",
	}
	in := DependencyInputs{
		DerivedAssets: []config.DerivedAsset{{Pattern: "book/diagrams/generated/{name}-light.svg", Inputs: []string{"book/diagrams/{name}.svg.tmpl", "book/style/*.css", "tools/gen.go"}}},
		Examples:      []execution.Example{{ID: "widget", Sources: []string{"examples/widget/main.go"}, Stdout: "examples/widget/stdout.txt"}},
	}
	deps, unresolved := SectionDependencies(depDoc(), in, fs)
	// The include is placed in the section of the nearest preceding block in
	// its file; an owned file brings its whole registered example.
	if got := paths(deps["sec-code"]); got != "examples/widget/main.go,examples/widget/stdout.txt" {
		t.Fatal(got)
	}
	// A generated figure maps to every declared input; a plain file is itself.
	if got := paths(deps["sec-figure"]); got != "book/diagrams/flow.svg.tmpl,book/img/photo.png,book/style/dark.css,book/style/light.css,examples/loose.go,tools/gen.go" {
		t.Fatal(got)
	}
	// An include outside any section is reported, never dropped; AsciiDoc
	// includes and absent optional includes are not code dependencies.
	if len(unresolved) != 1 || unresolved[0].File != "examples/early.go" || !strings.Contains(unresolved[0].Reason, "not inside an anchored section") {
		t.Fatalf("%+v", unresolved)
	}
	// Directory scope adds the example's other files, such as tests.
	in.ExampleScope = "directory"
	if deps, _ = SectionDependencies(depDoc(), in, fs); paths(deps["sec-code"]) != "examples/widget/main.go,examples/widget/main_test.go,examples/widget/stdout.txt" {
		t.Fatal(paths(deps["sec-code"]))
	}
	// A rule whose input matches nothing makes the figure unresolved.
	delete(fs, "book/diagrams/flow.svg.tmpl")
	_, unresolved = SectionDependencies(depDoc(), in, fs)
	if len(unresolved) != 2 || unresolved[0].Anchor != "sec-figure" || !strings.Contains(unresolved[0].Reason, "matches no file: book/diagrams/flow.svg.tmpl") {
		t.Fatalf("%+v", unresolved)
	}
}

// Freshness covers dependencies: an unrecorded or unreadable one is unknown,
// a changed one is stale, and only its dependents change state.
func TestFreshnessCoversDependencies(t *testing.T) {
	d := depDoc()
	d.Nodes[3].Attributes["source"] = "x"
	fs := mapFS{"examples/widget/main.go": "a", "examples/widget/stdout.txt": "c", "examples/loose.go": "d", "book/diagrams/flow.svg.tmpl": "e", "book/style/light.css": "f", "tools/gen.go": "h", "book/img/photo.png": "i"}
	in := DependencyInputs{
		DerivedAssets: []config.DerivedAsset{{Pattern: "book/diagrams/generated/{name}-light.svg", Inputs: []string{"book/diagrams/{name}.svg.tmpl", "book/style/*.css", "tools/gen.go"}}},
		Examples:      []execution.Example{{ID: "widget", Sources: []string{"examples/widget/main.go"}, Stdout: "examples/widget/stdout.txt"}},
	}
	inputs := ResolveSectionInputs(d, in, fs)
	rec := record("r1", d, "sec-code", "sec-figure")
	for _, a := range []string{"sec-code", "sec-figure"} {
		for _, dep := range inputs.Dependencies[a] {
			sum, _ := fs.Digest(dep.Path)
			rec.Assets = append(rec.Assets, ReviewAsset{dep.Path, sum})
		}
	}
	states := func() string {
		r := ReviewFreshness(d, []ReviewRecord{rec}, nil, ResolveSectionInputs(d, in, fs), nil)
		out := []string{}
		for _, s := range r.Sections {
			out = append(out, s.Anchor+"="+s.State)
		}
		return strings.Join(out, ",")
	}
	if got := states(); got != "sec-code=fresh,sec-figure=fresh" {
		t.Fatal(got)
	}
	fs["examples/widget/stdout.txt"] = "changed"
	if got := states(); got != "sec-code=stale,sec-figure=fresh" {
		t.Fatal(got)
	}
	fs["examples/widget/stdout.txt"] = "c"
	fs["book/style/light.css"] = "changed"
	if got := states(); got != "sec-code=fresh,sec-figure=stale" {
		t.Fatal(got)
	}
	fs["book/style/light.css"] = "f"
	fs["book/style/dark.css"] = "new theme"
	if got := states(); got != "sec-code=fresh,sec-figure=unknown" {
		t.Fatal(got)
	}
}

func pathMatch(pattern, name string) (bool, error) { return path.Match(pattern, name) }
func sortStrings(s []string)                       { sort.Strings(s) }

func dependencyRules() []config.DerivedAsset {
	return []config.DerivedAsset{{Pattern: "book/diagrams/generated/{name}-light.svg", Inputs: []string{"book/diagrams/{name}.svg.tmpl", "book/style/*.css", "tools/gen.go"}}}
}

// Directory scope stays one level deep; tree scope covers nested fixtures.
// Both skip hidden files such as .DS_Store unless the registry names them.
func TestExampleScopesAndHiddenFiles(t *testing.T) {
	fs := mapFS{
		"examples/widget/main.go": "a", "examples/widget/stdout.txt": "c", "examples/widget/main_test.go": "t",
		"examples/widget/.DS_Store": "junk", "examples/widget/testdata/a.txt": "x", "examples/widget/testdata/deeper/z.txt": "z",
		"examples/widget/testdata/.hidden": "h", "examples/widget/.cache/blob": "b", "examples/widget/.registered": "r",
		"examples/loose.go": "d", "book/img/photo.png": "i", "book/diagrams/flow.svg.tmpl": "e", "book/style/light.css": "f", "tools/gen.go": "h",
	}
	in := DependencyInputs{
		DerivedAssets: dependencyRules(),
		Examples:      []execution.Example{{ID: "widget", Sources: []string{"examples/widget/main.go", "examples/widget/.registered"}, Stdout: "examples/widget/stdout.txt"}},
	}
	for scope, want := range map[string]string{
		"directory": "examples/widget/.registered,examples/widget/main.go,examples/widget/main_test.go,examples/widget/stdout.txt",
		"tree":      "examples/widget/.registered,examples/widget/main.go,examples/widget/main_test.go,examples/widget/stdout.txt,examples/widget/testdata/a.txt,examples/widget/testdata/deeper/z.txt",
	} {
		in.ExampleScope = scope
		deps, _ := SectionDependencies(depDoc(), in, fs)
		if got := paths(deps["sec-code"]); got != want {
			t.Fatalf("%s:\n got %s\nwant %s", scope, got, want)
		}
	}
}

// RootFS.Walk lists nested regular files and skips symbolic links.
func TestRootFSWalk(t *testing.T) {
	dir := t.TempDir()
	for _, p := range []string{"ex/main.go", "ex/testdata/a.txt", "ex/testdata/deeper/z.txt"} {
		full := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(p), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(dir, "ex/main.go"), filepath.Join(dir, "ex/link.go")); err != nil {
		t.Fatal(err)
	}
	root, err := workspace.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(RootFS{Root: root}.Walk("ex"), ","); got != "ex/main.go,ex/testdata/a.txt,ex/testdata/deeper/z.txt" {
		t.Fatal(got)
	}
}
