package document

import (
	"slices"
	"strings"
	"testing"
)

func TestSemanticSnapshot(t *testing.T) {
	data := []byte(`{"schema_version":1,"format":"asciidoc","entry":"book.adoc","nodes":[{"kind":"paragraph","id":"block"}],"parser":{"name":"asciidoctor","version":"2.0.23"},"includes":["source.go","chapter.adoc"],"anchors":["inline","block"],"inline":[{"kind":"xref","owner":0,"attributes":{"refid":"inline"}},{"kind":"xref","owner":0,"attributes":{"refid":"missing"}},{"kind":"xref","owner":0,"attributes":{"refid":"remote","path":"other.adoc"}},{"kind":"image","owner":0,"attributes":{"alt":""}}]}`)
	d, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(d.Anchors(), []string{"block", "inline"}) {
		t.Fatal(d.Anchors())
	}
	p, err := d.IncludePaths()
	if err != nil || !slices.Equal(p, []string{"book.adoc", "chapter.adoc", "source.go"}) {
		t.Fatal(p, err)
	}
	f := strings.Join(d.Findings(), "\n")
	if !strings.Contains(f, "unresolved inline cross-reference missing") || !strings.Contains(f, "missing inline image alt text") || strings.Contains(f, "remote") {
		t.Fatal(f)
	}
}

func TestInvalidSemanticSnapshot(t *testing.T) {
	for _, data := range []string{
		`{"schema_version":1,"format":"x","entry":"book.adoc","nodes":[],"includes":[]}`,
		`{"schema_version":1,"format":"x","entry":"book.adoc","nodes":[],"parser":{"name":"x","version":"1"},"includes":["../escape"],"anchors":[],"inline":[]}`,
		`{"schema_version":1,"format":"x","entry":"book.adoc","nodes":[],"parser":{"name":"x","version":"1"},"includes":[],"anchors":[],"inline":[{"kind":"xref","owner":0,"attributes":{}}]}`,
		`{"schema_version":1,"format":"x","entry":"book.adoc","nodes":[],"parser":{"name":"x","version":"1"},"includes":[],"anchors":["a","a"],"inline":[]}`,
	} {
		if _, err := Decode([]byte(data)); err == nil {
			t.Fatalf("accepted invalid semantic snapshot: %s", data)
		}
	}
}

func TestSourceProvenance(t *testing.T) {
	data := `{"schema_version":1,"format":"asciidoc","entry":"book.adoc","parser":{"name":"asciidoctor","version":"2.0.23"},"nodes":[{"kind":"paragraph","path":"book.adoc","line":3}],"includes":["part.adoc"],"anchors":[],"inline":[{"kind":"link","owner":0,"source_path":"book.adoc","source_line":3,"source_precision":"block","attributes":{}}],"include_events":[{"path":"part.adoc","from_path":"book.adoc","from_line":5,"state":"present","selection":{"tag":"demo"}}],"unowned_inline":{"link":1}}`
	d, err := Decode([]byte(data))
	if err != nil || len(d.IncludeEvents) != 1 || d.UnownedInline["link"] != 1 {
		t.Fatal(d, err)
	}
	for _, invalid := range []string{
		strings.Replace(data, `"source_line":3`, `"source_line":4`, 1),
		strings.Replace(data, `"path":"book.adoc"`, `"path":"../escape"`, 1),
		strings.Replace(data, `"path":"book.adoc"`, `"path":"not-consumed.adoc"`, 1),
		strings.Replace(data, `"source_path":"book.adoc"`, `"source_path":"part.adoc"`, 1),
		strings.Replace(data, `"from_path":"book.adoc"`, `"from_path":"unknown.adoc"`, 1),
		strings.Replace(data, `"state":"present"`, `"state":"missing_optional"`, 1),
		strings.Replace(data, `"from_path":"book.adoc"`, `"from_path":"../escape"`, 1),
		strings.Replace(data, `"state":"present"`, `"state":"unknown"`, 1),
		strings.Replace(data, `"link":1`, `"link":0`, 1),
	} {
		if _, err := Decode([]byte(invalid)); err == nil {
			t.Fatal("accepted invalid provenance", invalid)
		}
	}
}

func TestDistinctOwnerAnchorCollision(t *testing.T) {
	data := []byte(`{"schema_version":1,"format":"asciidoc","entry":"book.adoc","parser":{"name":"asciidoctor","version":"2.0.23"},"nodes":[{"kind":"section","id":"same"},{"kind":"paragraph"},{"kind":"paragraph"}],"includes":[],"anchors":["same","inline"],"inline":[{"kind":"ref","id":"same","owner":1,"attributes":{}},{"kind":"ref","id":"inline","owner":1,"attributes":{}},{"kind":"ref","id":"inline","owner":1,"attributes":{}},{"kind":"ref","id":"inline","owner":2,"attributes":{}}]}`)
	d, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	findings := strings.Join(d.Findings(), "\n")
	if strings.Count(findings, "duplicate inline anchor") != 2 || !strings.Contains(findings, "duplicate inline anchor same") || !strings.Contains(findings, "duplicate inline anchor inline") {
		t.Fatal(findings)
	}
}
