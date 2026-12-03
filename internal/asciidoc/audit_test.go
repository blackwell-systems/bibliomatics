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
	for _, flag := range []string{"--pull=never", "--network=none", "--read-only", "--memory=1g", "--memory-swap=1g", "--cpus=2", "--pids-limit=128", "--cap-drop=ALL", "--security-opt=no-new-privileges", "type=bind,source=/copy,target=/book,readonly", "type=bind,source=/assets/extract.rb,target=/extractor.rb,readonly"} {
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

func TestBoundedParserOutput(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	b := boundedOutput{limit: 4, cancel: cancel}
	if n, err := b.Write([]byte("1234")); n != 4 || err != nil || b.overflow || ctx.Err() != nil {
		t.Fatal(n, err, b.overflow, ctx.Err())
	}
	if n, err := b.Write([]byte("56789")); n != 5 || err != nil || !b.overflow || ctx.Err() == nil || b.buffer.String() != "1234" {
		t.Fatal(n, err, b.overflow, ctx.Err(), b.buffer.String())
	}
}
