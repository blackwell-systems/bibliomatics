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

func TestStaticCompletionCandidates(t *testing.T) {
	cases := []struct {
		words []string
		want  string
	}{
		{[]string{"jo"}, "jobs"},
		{[]string{"jobs", "r"}, "run result reconcile"},
		{[]string{"help", "jobs", "r"}, "run result reconcile"},
		{[]string{"jobs", "run", "--ke"}, "--key"},
		{[]string{"jobs", "list", "--ke"}, ""},
		{[]string{"jobs", "preflight", "--allow"}, ""},
		{[]string{"check", "--root", ""}, ""},
		{[]string{"check", "-root", "book", "--rel"}, "--release"},
		{[]string{"check", "--root=book", "--rel"}, "--release"},
		{[]string{"check", "--run-examples", "--rel"}, "--release"},
		{[]string{"render-cache", "--", "echo", "--"}, ""},
		{[]string{"check", "positional", "--"}, ""},
		{[]string{"check", "--unknown", "--"}, ""},
		{[]string{"check", "--help", "--"}, ""},
		{[]string{"check", "--root=anything"}, ""},
	}
	for _, tc := range cases {
		if got := strings.Join(completionCandidates(tc.words), " "); got != tc.want {
			t.Errorf("%q: got %q want %q", tc.words, got, tc.want)
		}
	}
	for _, shell := range []string{"zsh", "fish", "powershell"} {
		var out, errs bytes.Buffer
		if code := run([]string{"completion", "--shell", shell}, &out, &errs); code != 0 ||
			!strings.Contains(out.String(), "completion --candidates --") {
			t.Fatal(shell, code, errs.String())
		}
	}
}
