package main

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestCommandRegistry(t *testing.T) {
	seen := map[string]bool{}
	for _, entry := range commandRegistry() {
		d := entry.description
		if d.Name == "" || d.Summary == "" || d.Group == "" || d.Authority == "" || entry.run == nil || seen[d.Name] {
			t.Fatalf("invalid or duplicate command: %+v", d)
		}
		seen[d.Name] = true
		children := map[string]bool{}
		for _, child := range d.Children {
			if child.Name == "" || child.Summary == "" || child.Group == "" || child.Authority == "" || children[child.Name] {
				t.Fatalf("invalid or duplicate subcommand: %+v", child)
			}
			children[child.Name] = true
		}
	}
	for _, args := range [][]string{nil, {"missing-command"}, {"commands", "--format", "bad"}, {"commands", "unexpected"}} {
		var out, errs bytes.Buffer
		if code := run(args, &out, &errs); code != 2 || out.Len() != 0 {
			t.Fatalf("invalid invocation %v: code=%d, stdout=%q", args, code, out.String())
		}
	}
}

func TestCommandDiscovery(t *testing.T) {
	var out, errs bytes.Buffer
	if code := run([]string{"commands"}, &out, &errs); code != 0 || errs.Len() != 0 {
		t.Fatalf("discovery failed: %d %s", code, errs.String())
	}
	var c commandCatalog
	if err := json.Unmarshal(out.Bytes(), &c); err != nil || c.SchemaVersion != 1 || len(c.Commands) != len(commandRegistry()) {
		t.Fatalf("bad catalog: %v", err)
	}
	first := out.String()
	out.Reset()
	if code := run([]string{"commands", "--format", "json"}, &out, &errs); code != 0 || out.String() != first {
		t.Fatal("non-deterministic command metadata")
	}
	out.Reset()
	if code := run([]string{"commands", "--format", "markdown"}, &out, &errs); code != 0 {
		t.Fatal(code, errs.String())
	}
	doc, err := os.ReadFile("../../docs/reference/command-catalog.md")
	if err != nil || strings.ReplaceAll(string(doc), "\r\n", "\n") != out.String() {
		t.Fatal("command catalog drift; regenerate using commands --format markdown", err)
	}
}

func TestRegisteredHelpPaths(t *testing.T) {
	for _, entry := range commandRegistry() {
		d := entry.description
		paths := [][]string{{d.Name, "--help"}}
		for _, child := range d.Children {
			paths = append(paths, []string{d.Name, child.Name, "--help"})
		}
		for _, path := range paths {
			t.Run(strings.Join(path, " "), func(t *testing.T) {
				var out, errs bytes.Buffer
				if code := run(path, &out, &errs); code != 0 || out.Len()+errs.Len() == 0 {
					t.Fatalf("help path failed: %d %s %s", code, out.String(), errs.String())
				}
			})
		}
	}
}
