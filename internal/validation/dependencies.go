package validation

import (
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/blackwell-systems/bibliomatics/internal/config"
	"github.com/blackwell-systems/bibliomatics/internal/document"
	"github.com/blackwell-systems/bibliomatics/internal/execution"
)

// FileSystem is the read access dependency resolution needs: a root-relative
// file's SHA-256, and the regular files matching a root-relative pattern
// with * wildcards within segments, or in one directory.
type FileSystem interface {
	Digest(p string) (string, bool)
	Read(p string) ([]byte, bool)
	Glob(pattern string) []string
	List(dir string) []string
	// Walk lists every regular file under dir, recursively.
	Walk(dir string) []string
}

// DependencyInputs is what a project declares about its dependencies.
type DependencyInputs struct {
	DerivedAssets []config.DerivedAsset
	Examples      []execution.Example
	ExampleScope  string
}

// Dependency is one file a section depends on beyond its own text, and why.
type Dependency struct {
	Path string `json:"path"`
	// Via names the shown or included file that brought it in.
	Via string `json:"via"`
}

// UnresolvedDependency is a shown or included file whose inputs cannot be
// determined. A section with one is never fresh.
type UnresolvedDependency struct {
	Anchor string `json:"anchor,omitempty"`
	File   string `json:"file"`
	Reason string `json:"reason"`
}

// SectionDependencies lists, per section anchor, the files each section
// depends on beyond its own text: images it shows (expanded to their
// declared inputs when generated) and code files it includes (expanded to
// the registered example that owns them). Include directives are placed in
// the section of the nearest preceding block in the same file; includes that
// cannot be placed are returned as unresolved with a reason, never dropped.
func SectionDependencies(d document.Document, in DependencyInputs, fs FileSystem) (map[string][]Dependency, []UnresolvedDependency) {
	deps := map[string][]Dependency{}
	unresolved := []UnresolvedDependency{}
	seen := map[string]map[string]bool{}
	add := func(anchor, p, via string) {
		if seen[anchor] == nil {
			seen[anchor] = map[string]bool{}
		}
		if !seen[anchor][p] {
			seen[anchor][p] = true
			deps[anchor] = append(deps[anchor], Dependency{p, via})
		}
	}
	x := d.NewSectionIndex()
	anchorOf := func(node int) string {
		s := x.SectionOfNode(node)
		if s < 0 {
			return ""
		}
		return d.Nodes[s].ID
	}
	// Images.
	for _, c := range d.SectionContents() {
		for _, a := range c.Assets {
			if a.Path == "" {
				unresolved = append(unresolved, UnresolvedDependency{c.Anchor, a.Target, "remote or unresolvable image target"})
				continue
			}
			inputs, matched, reason := derivedInputs(a.Path, in.DerivedAssets, fs)
			switch {
			case matched && reason != "":
				unresolved = append(unresolved, UnresolvedDependency{c.Anchor, a.Path, reason})
			case matched:
				for _, p := range inputs {
					add(c.Anchor, p, a.Path)
				}
			default:
				add(c.Anchor, a.Path, a.Path)
			}
		}
	}
	// Code includes.
	owners := map[string]execution.Example{}
	for _, e := range in.Examples {
		for _, s := range e.Sources {
			owners[path.Clean(s)] = e
		}
		if e.Stdout != "" {
			owners[path.Clean(e.Stdout)] = e
		}
	}
	byFile := map[string][]int{}
	for i, n := range d.Nodes {
		if n.Path != "" && n.Line != nil {
			byFile[n.Path] = append(byFile[n.Path], i)
		}
	}
	for _, ev := range d.IncludeEvents {
		if ev.State != "present" || isAsciiDoc(ev.Path) {
			continue
		}
		node := -1
		if ev.FromLine != nil {
			best := 0
			for _, i := range byFile[ev.FromPath] {
				if l := *d.Nodes[i].Line; l <= *ev.FromLine && l >= best {
					best, node = l, i
				}
			}
		}
		anchor := ""
		if node >= 0 {
			anchor = anchorOf(node)
		}
		if anchor == "" {
			reason := "include directive is not inside an anchored section"
			if node < 0 {
				reason = "include directive location is unknown"
			}
			unresolved = append(unresolved, UnresolvedDependency{"", ev.Path, reason})
			continue
		}
		file := path.Clean(ev.Path)
		e, owned := owners[file]
		if !owned {
			add(anchor, file, file)
			continue
		}
		files := append([]string{}, e.Sources...)
		if e.Stdout != "" {
			files = append(files, e.Stdout)
		}
		switch in.ExampleScope {
		case "directory":
			for _, s := range e.Sources {
				files = append(files, visible(fs.List(path.Dir(s)), path.Dir(s))...)
			}
		case "tree":
			for _, s := range e.Sources {
				files = append(files, visible(fs.Walk(path.Dir(s)), path.Dir(s))...)
			}
		}
		for _, f := range files {
			add(anchor, path.Clean(f), file)
		}
	}
	for a := range deps {
		sort.Slice(deps[a], func(i, j int) bool { return deps[a][i].Path < deps[a][j].Path })
	}
	return deps, unresolved
}

func isAsciiDoc(p string) bool {
	for _, ext := range []string{".adoc", ".asciidoc", ".ad", ".asc"} {
		if strings.HasSuffix(p, ext) {
			return true
		}
	}
	return false
}

// derivedInputs applies the first rule whose pattern matches p. A matching
// rule whose inputs resolve to no file is reported, never treated as fresh.
func derivedInputs(p string, rules []config.DerivedAsset, fs FileSystem) ([]string, bool, string) {
	for _, r := range rules {
		re := regexp.MustCompile("^" + strings.ReplaceAll(regexp.QuoteMeta(r.Pattern), regexp.QuoteMeta("{name}"), "([^/]+)") + "$")
		m := re.FindStringSubmatch(p)
		if m == nil {
			continue
		}
		name := ""
		if len(m) > 1 {
			name = m[1]
		}
		out := []string{}
		for _, input := range r.Inputs {
			matches := fs.Glob(strings.ReplaceAll(input, "{name}", name))
			if len(matches) == 0 {
				return nil, true, "derived asset input matches no file: " + strings.ReplaceAll(input, "{name}", name)
			}
			out = append(out, matches...)
		}
		return out, true, ""
	}
	return nil, false, ""
}

// visible drops files whose path below dir has a component starting with a
// dot, such as .DS_Store or editor swap files. Registered sources are added
// separately, so a deliberately registered hidden file still counts.
func visible(files []string, dir string) []string {
	out := []string{}
	for _, f := range files {
		rel := strings.TrimPrefix(f, dir+"/")
		hidden := false
		for _, part := range strings.Split(rel, "/") {
			if strings.HasPrefix(part, ".") {
				hidden = true
			}
		}
		if !hidden {
			out = append(out, f)
		}
	}
	return out
}
