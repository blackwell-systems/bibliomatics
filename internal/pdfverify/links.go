package pdfverify

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

type Links struct {
	Internal int `json:"internal"`
	External int `json:"external"`
	Invalid  int `json:"invalid"`
}

type pdfObject struct {
	Value any `json:"value"`
}
type objectGraph struct {
	Version int `json:"version"`
	Pages   []struct {
		Object string `json:"object"`
	} `json:"pages"`
	QPDF []json.RawMessage `json:"qpdf"`
}

var objectRef = regexp.MustCompile(`^[0-9]+ [0-9]+ R$`)

func dereference(v any, objects map[string]pdfObject) (any, error) {
	seen := map[string]bool{}
	for {
		ref, ok := v.(string)
		if !ok || !objectRef.MatchString(ref) {
			return v, nil
		}
		if seen[ref] || len(seen) >= 64 {
			return nil, fmt.Errorf("cyclic or excessive PDF object reference")
		}
		seen[ref] = true
		o, ok := objects["obj:"+ref]
		if !ok || o.Value == nil {
			return nil, fmt.Errorf("missing PDF object %s", ref)
		}
		v = o.Value
	}
}

func dictionary(v any, objects map[string]pdfObject) (map[string]any, error) {
	v, err := dereference(v, objects)
	if err != nil {
		return nil, err
	}
	d, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("expected PDF dictionary")
	}
	return d, nil
}

func targetPage(v any, objects map[string]pdfObject, pages map[string]int, named map[string]int) (int, error) {
	v, err := dereference(v, objects)
	if err != nil {
		return 0, err
	}
	switch dest := v.(type) {
	case string:
		name := strings.TrimPrefix(dest, "u:")
		if strings.HasPrefix(dest, "/") {
			name = strings.TrimPrefix(dest, "/")
		}
		if (!strings.HasPrefix(dest, "u:") && !strings.HasPrefix(dest, "/")) || named[name] == 0 {
			return 0, fmt.Errorf("missing or unsupported named destination %q", dest)
		}
		return named[name], nil
	case []any:
		if len(dest) < 2 {
			return 0, fmt.Errorf("invalid explicit destination")
		}
		ref, _ := dest[0].(string)
		view, _ := dest[1].(string)
		sizes := map[string]int{"/XYZ": 5, "/Fit": 2, "/FitH": 3, "/FitV": 3, "/FitR": 6, "/FitB": 2, "/FitBH": 3, "/FitBV": 3}
		if pages[ref] == 0 || sizes[view] != len(dest) {
			return 0, fmt.Errorf("invalid explicit destination page or view")
		}
		for _, arg := range dest[2:] {
			if arg != nil {
				if _, ok := arg.(float64); !ok {
					return 0, fmt.Errorf("invalid explicit destination coordinate")
				}
			}
		}
		return pages[ref], nil
	default:
		return 0, fmt.Errorf("unsupported internal destination")
	}
}

// inspectLinks uses qpdf's JSON v2 object graph, not PDF syntax scanning.
// External destinations are counted, never opened or asserted reachable.
// linkVisit is one link annotation: an internal link that resolved, an
// external target (with its URI when the action carries one), or an invalid
// link with the reason.
type linkVisit struct {
	page     int
	internal bool
	external bool
	uri      string
	invalid  string
}

// walkLinks visits every link annotation in a qpdf JSON v2 object graph.
func walkLinks(data []byte, pageCount int, named map[string]int, visit func(linkVisit)) error {
	var graph objectGraph
	if err := json.Unmarshal(data, &graph); err != nil {
		return err
	}
	if graph.Version != 2 || len(graph.QPDF) != 2 || len(graph.Pages) != pageCount {
		return fmt.Errorf("unexpected qpdf JSON version or page count")
	}
	var objects map[string]pdfObject
	if err := json.Unmarshal(graph.QPDF[1], &objects); err != nil || objects == nil {
		return fmt.Errorf("invalid qpdf object graph")
	}
	pages := map[string]int{}
	for i, p := range graph.Pages {
		if !objectRef.MatchString(p.Object) || pages[p.Object] != 0 {
			return fmt.Errorf("invalid or duplicate page object")
		}
		pages[p.Object] = i + 1
	}
	for i, p := range graph.Pages {
		d, err := dictionary(p.Object, objects)
		if err != nil {
			return err
		}
		v, err := dereference(d["/Annots"], objects)
		if err != nil {
			return err
		}
		if v == nil {
			continue
		}
		annots, ok := v.([]any)
		if !ok {
			return fmt.Errorf("page %d: invalid annotation array", i+1)
		}
		for _, a := range annots {
			annot, err := dictionary(a, objects)
			if err != nil {
				return err
			}
			if annot["/Subtype"] != "/Link" {
				continue
			}
			dest, hasDest := annot["/Dest"]
			action, hasAction := annot["/A"]
			bad := func(msg string) { visit(linkVisit{page: i + 1, invalid: msg}) }
			if hasDest && hasAction {
				bad("link has both destination and action")
				continue
			}
			if hasAction {
				act, err := dictionary(action, objects)
				if err != nil {
					return err
				}
				if act["/Next"] != nil {
					bad("chained link action is not supported")
					continue
				}
				switch act["/S"] {
				case "/GoTo":
					dest = act["/D"]
				case "/URI", "/GoToR", "/GoToE":
					uri, _ := dereference(act["/URI"], objects)
					text, _ := uri.(string)
					visit(linkVisit{page: i + 1, external: true, uri: strings.TrimPrefix(text, "u:")})
					continue
				default:
					bad("unsupported link action")
					continue
				}
			}
			if _, err := targetPage(dest, objects, pages, named); err != nil {
				bad(err.Error())
			} else {
				visit(linkVisit{page: i + 1, internal: true})
			}
		}
	}
	return nil
}

func (r *Report) inspectLinks(data []byte, minimum int) error {
	r.Links = &Links{}
	err := walkLinks(data, r.Pages, r.Destinations, func(v linkVisit) {
		switch {
		case v.invalid != "":
			r.Links.Invalid++
			r.add("internal-link", v.page, v.invalid)
		case v.external:
			r.Links.External++
		default:
			r.Links.Internal++
		}
	})
	if err != nil {
		return err
	}
	if r.Links.Internal < minimum {
		r.add("internal-link-count", 0, fmt.Sprintf("expected at least %d resolved internal links, got %d", minimum, r.Links.Internal))
	}
	return nil
}
