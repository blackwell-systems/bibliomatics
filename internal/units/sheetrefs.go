package units

import (
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/blackwell-systems/bibliomatics/internal/workspace"
)

// Resources a linked style sheet loads (fonts, images, imported sheets) can
// change every unit's layout or paint, so they are inputs of every unit
// render and of the edition key, like the sheets themselves. They are
// optional inputs: the renderer ignores a reference whose file is missing,
// and a missing file is recorded as absent, so its later appearance is a
// change. A reference this cannot follow (another scheme, a root-relative
// path or one outside the book root) is recorded with its sheet in the unit
// render identity and in the manifest, never ignored.

// sheetResources is what the linked sheets reference, read recursively
// through @import.
type sheetResources struct {
	optional   []string // book-relative local files (present or absent), sorted
	unresolved []string // "sheet: reference" for references not followed, sorted
}

var urlScheme = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*:`)

// localReference resolves a resource reference made by the document or
// sheet at base (a file path) to a local file: follow is false for a
// reference to nothing loadable (empty, a fragment of the same document, a
// data: URI) and for one not followed, which record reports (another
// scheme, a root-relative path or one outside the book root). A query or
// fragment is not part of the file name, and percent escapes are decoded.
func localReference(root workspace.Root, base, ref string) (abs, rel string, follow, record bool) {
	if ref == "" || strings.HasPrefix(ref, "#") || strings.HasPrefix(strings.ToLower(ref), "data:") {
		return "", "", false, false
	}
	if urlScheme.MatchString(ref) || strings.HasPrefix(ref, "/") || strings.HasPrefix(ref, `\`) {
		return "", "", false, true
	}
	p := ref
	if i := strings.IndexAny(p, "?#"); i >= 0 {
		p = p[:i]
	}
	if p == "" {
		return "", "", false, false // only a query or fragment: the document itself
	}
	if u, err := url.PathUnescape(p); err == nil {
		p = u
	}
	abs = filepath.Join(filepath.Dir(base), filepath.FromSlash(path.Clean(p)))
	rel, err := root.Relative(abs)
	if err != nil {
		return "", "", false, true
	}
	return abs, rel, true, false
}

// readSheetResources follows every resource reference of the linked sheets
// (paths are absolute) and of the sheets they import. A path already among
// the required inputs is not repeated as optional.
func readSheetResources(root workspace.Root, sheets []string, required []string) (*sheetResources, error) {
	skip := map[string]bool{}
	for _, r := range required {
		skip[r] = true
	}
	optional, unresolved := map[string]bool{}, map[string]bool{}
	visited := map[string]bool{}
	var visit func(sheet string, text []byte, linked bool) error
	visit = func(sheet string, text []byte, linked bool) error {
		if visited[sheet] {
			return nil
		}
		visited[sheet] = true
		sheetRel, err := root.Relative(sheet)
		if err != nil {
			return err
		}
		if !linked && !skip[sheetRel] {
			optional[sheetRel] = true
		}
		refs, imports, err := cssReferences(string(text))
		if err != nil {
			return fmt.Errorf("%s: %w", sheetRel, err)
		}
		resolve := func(ref string) (string, bool) {
			abs, rel, follow, record := localReference(root, sheet, ref)
			if record {
				unresolved[sheetRel+": "+ref] = true
			}
			if !follow {
				return "", false
			}
			if !skip[rel] {
				optional[rel] = true
			}
			return abs, true
		}
		for _, ref := range refs {
			resolve(ref)
		}
		for _, ref := range imports {
			abs, ok := resolve(ref)
			if !ok {
				continue
			}
			b, err := os.ReadFile(abs)
			if os.IsNotExist(err) {
				continue // recorded as an absent optional input
			}
			if err != nil {
				return err
			}
			if err := visit(abs, b, false); err != nil {
				return err
			}
		}
		return nil
	}
	for _, s := range sheets {
		b, err := os.ReadFile(s)
		if err != nil {
			return nil, err
		}
		if err := visit(s, b, true); err != nil {
			return nil, err
		}
	}
	r := &sheetResources{optional: []string{}, unresolved: []string{}}
	for p := range optional {
		r.optional = append(r.optional, p)
	}
	for u := range unresolved {
		r.unresolved = append(r.unresolved, u)
	}
	sort.Strings(r.optional)
	sort.Strings(r.unresolved)
	return r, nil
}

// cssReferences returns every resource a style sheet references: url() in
// any property or rule (@font-face src included), the strings of
// image-set() (and -webkit-image-set()), and @import targets (a string or a
// url()), separately. Comments are skipped; a reference with a backslash
// escape is refused rather than misread.
func cssReferences(css string) (refs, imports []string, err error) {
	n := len(css)
	fold := func(i int, word string) bool {
		return i+len(word) <= n && strings.EqualFold(css[i:i+len(word)], word)
	}
	ident := func(c byte) bool {
		return c == '-' || c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
	}
	// readString reads the quoted string at i and returns its value and the
	// index after it, and whether it holds an escape.
	readString := func(i int) (string, int, bool, error) {
		q, j, escaped := css[i], i+1, false
		for j < n && css[j] != q {
			if css[j] == '\\' {
				escaped = true
				j++
			}
			j++
		}
		if j >= n {
			return "", 0, false, fmt.Errorf("unterminated string")
		}
		return css[i+1 : j], j + 1, escaped, nil
	}
	importing := false // inside an @import prelude
	var sets []int     // paren depths at which image-set() calls opened
	depth := 0
	add := func(ref string) {
		ref = strings.TrimSpace(ref)
		if importing {
			imports = append(imports, ref)
		} else {
			refs = append(refs, ref)
		}
	}
	for i := 0; i < n; {
		c := css[i]
		switch {
		case c == '/' && i+1 < n && css[i+1] == '*':
			end := strings.Index(css[i+2:], "*/")
			if end < 0 {
				return nil, nil, fmt.Errorf("unterminated comment")
			}
			i += end + 4
		case c == '"' || c == '\'':
			s, next, escaped, err := readString(i)
			if err != nil {
				return nil, nil, err
			}
			if importing || len(sets) > 0 {
				if escaped {
					return nil, nil, fmt.Errorf("escaped resource reference %q is not supported", s)
				}
				add(s)
				if importing {
					importing = false // only the first target; media queries follow
				}
			}
			i = next
		case (c == 'u' || c == 'U') && fold(i, "url(") && (i == 0 || !ident(css[i-1])):
			j := i + 4
			for j < n && strings.IndexByte(" \t\r\n\f", css[j]) >= 0 {
				j++
			}
			var ref string
			if j < n && (css[j] == '"' || css[j] == '\'') {
				s, next, escaped, err := readString(j)
				if err != nil {
					return nil, nil, err
				}
				if escaped {
					return nil, nil, fmt.Errorf("escaped resource reference %q is not supported", s)
				}
				ref, j = s, next
				for j < n && strings.IndexByte(" \t\r\n\f", css[j]) >= 0 {
					j++
				}
				if j >= n || css[j] != ')' {
					return nil, nil, fmt.Errorf("malformed url()")
				}
			} else {
				end := strings.IndexByte(css[j:], ')')
				if end < 0 {
					return nil, nil, fmt.Errorf("unterminated url()")
				}
				ref = css[j : j+end]
				if strings.ContainsAny(ref, `\"'(`) {
					return nil, nil, fmt.Errorf("escaped or malformed url(%s) is not supported", ref)
				}
				j += end
			}
			add(ref)
			if importing {
				importing = false
			}
			i = j + 1
		case (c == 'i' || c == 'I') && fold(i, "image-set(") && (i == 0 || !ident(css[i-1]) || (i >= 8 && fold(i-8, "-webkit-"))):
			depth++
			sets = append(sets, depth)
			i += len("image-set(")
		case c == '@' && fold(i, "@import") && (i+7 >= n || !ident(css[i+7])):
			importing = true
			i += 7
		case c == '(':
			depth++
			i++
		case c == ')':
			if len(sets) > 0 && sets[len(sets)-1] == depth {
				sets = sets[:len(sets)-1]
			}
			depth--
			i++
		case c == ';' || c == '{' || c == '}':
			importing = false
			i++
		default:
			i++
		}
	}
	return refs, imports, nil
}
