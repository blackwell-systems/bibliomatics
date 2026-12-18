package units

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"unicode/utf16"
)

// PDF structure work goes through qpdf's JSON v2 interface: a file is read as
// an object graph and changed by an update applied with --update-from-json.

type dict = map[string]any

var refPattern = regexp.MustCompile(`^[0-9]+ [0-9]+ R$`)

func isRef(v any) bool {
	s, ok := v.(string)
	return ok && refPattern.MatchString(s)
}

// graph is a qpdf JSON v2 object graph.
type graph struct {
	header  dict
	objects map[string]any
	pages   []string
	index   map[string]int
}

func qpdfJSON(pdf string, extra ...string) ([]byte, error) {
	args := append([]string{"--json=2", "--json-key=qpdf", "--json-key=pages"}, extra...)
	cmd := exec.Command("qpdf", append(args, pdf)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("qpdf --json %s: %v %s", pdf, err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}

func decodeJSON(b []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber() // Keep PDF real numbers exactly as written.
	return dec.Decode(v)
}

func loadGraph(pdf string, extra ...string) (*graph, error) {
	b, err := qpdfJSON(pdf, append([]string{"--json-stream-data=none"}, extra...)...)
	if err != nil {
		return nil, err
	}
	return parseGraph(b)
}

func parseGraph(b []byte) (*graph, error) {
	var data struct {
		Qpdf  []json.RawMessage `json:"qpdf"`
		Pages []struct {
			Object   string   `json:"object"`
			Contents []string `json:"contents"`
		} `json:"pages"`
	}
	if err := json.Unmarshal(b, &data); err != nil || len(data.Qpdf) != 2 {
		return nil, fmt.Errorf("unexpected qpdf JSON: %v", err)
	}
	g := &graph{index: map[string]int{}}
	if err := decodeJSON(data.Qpdf[0], &g.header); err != nil {
		return nil, err
	}
	if err := decodeJSON(data.Qpdf[1], &g.objects); err != nil {
		return nil, err
	}
	for i, p := range data.Pages {
		g.pages = append(g.pages, p.Object)
		g.index[p.Object] = i
	}
	return g, nil
}

// get resolves indirect references to the referenced value (a stream's dictionary).
func (g *graph) get(v any) any {
	for seen := 0; isRef(v); seen++ {
		if seen > 32 {
			return nil
		}
		entry, _ := g.objects["obj:"+v.(string)].(dict)
		if val, ok := entry["value"]; ok {
			v = val
		} else if s, ok := entry["stream"].(dict); ok {
			v = s["dict"]
		} else {
			return nil
		}
	}
	return v
}

func (g *graph) getDict(v any) dict {
	d, _ := g.get(v).(dict)
	return d
}

func (g *graph) getList(v any) []any {
	l, _ := g.get(v).([]any)
	return l
}

func (g *graph) rootRef() string {
	trailer, _ := g.objects["trailer"].(dict)
	value, _ := trailer["value"].(dict)
	s, _ := value["/Root"].(string)
	return s
}

func (g *graph) root() dict { return g.getDict(g.rootRef()) }

func (g *graph) maxObject() int {
	n, _ := g.header["maxobjectid"].(json.Number)
	v, _ := n.Int64()
	return int(v)
}

func number(v any) (int, bool) {
	switch n := v.(type) {
	case json.Number:
		i, err := n.Int64()
		return int(i), err == nil
	case int:
		return n, true
	case float64:
		return int(n), float64(int(n)) == n
	}
	return 0, false
}

// clone copies a JSON value deeply.
func clone(v any) any {
	switch t := v.(type) {
	case dict:
		out := make(dict, len(t))
		for k, x := range t {
			out[k] = clone(x)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, x := range t {
			out[i] = clone(x)
		}
		return out
	}
	return v
}

// pdfText returns the text of a qpdf JSON string value ("u:" encoding only).
func pdfText(v any) (string, error) {
	s, ok := v.(string)
	if !ok || !strings.HasPrefix(s, "u:") {
		return "", fmt.Errorf("unsupported PDF string encoding")
	}
	return s[2:], nil
}

// Renderer destination names: "viv-id-" and the URL with every UTF-16 code
// unit outside [-a-zA-Z0-9_] written as ":" and four lowercase hex digits
// (Vivliostyle Core transformFragment and escapeNameStrToHex).
const destPrefix = "viv-id-"

func safeUnit(u uint16) bool {
	return u == '-' || u == '_' || (u >= '0' && u <= '9') || (u >= 'a' && u <= 'z') || (u >= 'A' && u <= 'Z')
}

func encodeDest(url string) string {
	var b strings.Builder
	b.WriteString(destPrefix)
	for _, u := range utf16.Encode([]rune(url)) {
		if safeUnit(u) {
			b.WriteByte(byte(u))
		} else {
			fmt.Fprintf(&b, ":%04x", u)
		}
	}
	return b.String()
}

// decodeDest returns the document URL and fragment of a destination name.
func decodeDest(name string) (string, string, error) {
	if !strings.HasPrefix(name, destPrefix) {
		return "", "", fmt.Errorf("not a renderer destination name: %s", name)
	}
	text := name[len(destPrefix):]
	var units []uint16
	for i := 0; i < len(text); {
		if text[i] == ':' {
			if i+5 > len(text) {
				return "", "", fmt.Errorf("malformed destination name: %s", name)
			}
			var u uint16
			if _, err := fmt.Sscanf(text[i+1:i+5], "%04x", &u); err != nil {
				return "", "", fmt.Errorf("malformed destination name: %s", name)
			}
			units = append(units, u)
			i += 5
		} else {
			units = append(units, uint16(text[i]))
			i++
		}
	}
	url := string(utf16.Decode(units))
	doc, frag, _ := strings.Cut(url, "#")
	return doc, frag, nil
}

// documentOf is the file name a served URL addresses.
func documentOf(url string) string {
	path := url
	if i := strings.Index(path, "://"); i >= 0 {
		path = path[i+3:]
		if j := strings.Index(path, "/"); j >= 0 {
			path = path[j:]
		}
	}
	path, _, _ = strings.Cut(path, "?")
	return path[strings.LastIndex(path, "/")+1:]
}
