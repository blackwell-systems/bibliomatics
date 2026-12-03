package asciidoc

import (
	"context"
	"encoding/json"
	"github.com/blackwell-systems/technical-book-toolkit/internal/document"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestAuditCommand(t *testing.T) {
	if os.Getuid() < 0 {
		t.Skip("POSIX only")
	}
	cmd, e := auditCommand("/copy", "/assets/extract.rb", "parser:pin", "book.adoc", []string{"edition=dark"})
	if e != nil {
		t.Fatal(e)
	}
	for _, flag := range []string{"--pull=never", "--network=none", "--read-only", "--cap-drop=ALL", "--security-opt=no-new-privileges", "type=bind,source=/copy,target=/book,readonly", "type=bind,source=/assets/extract.rb,target=/extractor.rb,readonly"} {
		if !slices.Contains(cmd, flag) {
			t.Fatal(flag, cmd)
		}
	}
	if !slices.Equal(cmd[len(cmd)-2:], []string{"--attribute", "edition=dark"}) {
		t.Fatal(cmd)
	}
	if _, e = auditCommand("/copy", "/assets/extract.rb", "--privileged", "book.adoc", nil); e == nil {
		t.Fatal("accepted option as image")
	}
}
func TestAuditSummary(t *testing.T) {
	d, e := document.Decode([]byte(`{"schema_version":1,"format":"asciidoc","entry":"x","nodes":[{"kind":"listing","attributes":{"source":"private listing text"}}]}`))
	if e != nil {
		t.Fatal(e)
	}
	b, e := json.Marshal(summarize(d, "parser:pin", nil))
	if e != nil || strings.Contains(string(b), "private listing text") {
		t.Fatal(string(b), e)
	}
	if _, e = Audit(context.Background(), t.TempDir(), "../outside", "parser:pin", nil); e == nil {
		t.Fatal("accepted escaped entry")
	}
}
