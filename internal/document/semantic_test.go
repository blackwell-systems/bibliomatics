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
