package execution

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"testing"
	"time"
)

func TestAdapters(t *testing.T) {
	r, e := NewRegistry(map[string]json.RawMessage{"golang": json.RawMessage(`{"adapter":"go","version":"1.23"}`), "py": json.RawMessage(`{"adapter":"python"}`), "js": json.RawMessage(`{"adapter":"node"}`), "rs": json.RawMessage(`{"adapter":"rust"}`)})
	if e != nil {
		t.Fatal(e)
	}
	for _, tc := range []struct {
		row  Example
		want []string
	}{
		{Example{Language: "golang", Args: []string{"."}}, []string{"go", "run", "."}},
		{Example{Language: "py", Action: "module", Args: []string{"pkg.test"}}, []string{"python3", "-m", "pkg.test"}},
		{Example{Language: "js", Action: "test", Args: []string{"x.js"}}, []string{"node", "--test", "x.js"}},
		{Example{Language: "rs", Action: "check"}, []string{"cargo", "check"}},
		{Example{Command: []string{"tool", "arg"}}, []string{"tool", "arg"}},
	} {
		_, got, e := r.Resolve(tc.row)
		if e != nil || !reflect.DeepEqual(got, tc.want) {
			t.Fatal(got, e)
		}
	}
	for _, row := range []Example{{Language: "unknown"}, {Language: "py", Args: []string{"-c", "bad"}}, {Language: "golang", Command: []string{"go"}}, {Command: []string{"x", ""}}} {
		if _, _, e := r.Resolve(row); e == nil {
			t.Fatal("accepted", row)
		}
	}
	if VersionMatches("3.14.0", "3.1") || !VersionMatches("3.14.0", "3.14") {
		t.Fatal("incorrect version matching")
	}
}
func TestExecution(t *testing.T) {
	if os.Getenv("BOOKTOOL_EXEC_HELPER") == "1" {
		os.Stdout.WriteString("hello\n")
		os.Exit(7)
	}
	t.Setenv("BOOKTOOL_EXEC_HELPER", "1")
	r, e := Run(context.Background(), t.TempDir(), []string{os.Args[0], "-test.run=^TestExecution$"}, 5*time.Second)
	if e != nil || r.Exit != 7 || !EqualOutput(r.Stdout, []byte("hello\r\n")) {
		t.Fatal(r, e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := Run(ctx, t.TempDir(), []string{os.Args[0]}, time.Second); e == nil {
		t.Fatal("accepted cancelled execution")
	}
}
