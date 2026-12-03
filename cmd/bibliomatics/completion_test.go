package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestCompletionAndReference(t *testing.T) {
	var out, errs bytes.Buffer
	if code := run([]string{"completion", "--shell", "bash"}, &out, &errs); code != 0 || errs.Len() != 0 {
		t.Fatal(code, errs.String())
	}
	if !strings.Contains(out.String(), "complete -F _bibliomatics_complete bibliomatics") || !strings.Contains(out.String(), "--input-sha256") {
		t.Fatal("incomplete Bash script")
	}
	out.Reset()
	if code := run([]string{"completion", "--shell", "unknown"}, &out, &errs); code != 2 || out.Len() != 0 {
		t.Fatal("unsupported shell accepted")
	}
	out.Reset()
	errs.Reset()
	if code := run([]string{"commands", "--format", "reference"}, &out, &errs); code != 0 || errs.Len() != 0 {
		t.Fatal(code, errs.String())
	}
	for _, d := range catalog().Commands {
		if !strings.Contains(out.String(), "## bibliomatics "+d.Name+"\n") {
			t.Fatal("missing command", d.Name)
		}
		for _, child := range d.Children {
			if !strings.Contains(out.String(), "## bibliomatics "+d.Name+" "+child.Name+"\n") {
				t.Fatal("missing action", child.Name)
			}
		}
	}
}
