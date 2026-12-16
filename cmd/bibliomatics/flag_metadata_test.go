package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestNativeFlagMetadata(t *testing.T) {
	var check commandDescription
	for _, d := range catalog().Commands {
		if d.Name == "check" {
			check = d
		}
	}
	if !check.FlagsComplete || len(check.Flags) == 0 {
		t.Fatal("check flag registration missing")
	}
	flags := map[string]flagDescription{}
	for _, f := range check.Flags {
		flags[f.Name] = f
	}
	if f := flags["root"]; f.Type != "string" || f.Default != "." {
		t.Fatal(f)
	}
	if f := flags["release"]; f.Type != "bool" || f.Default != "false" {
		t.Fatal(f)
	}
	if f := flags["attribute"]; !f.Repeatable || f.Type != "string" {
		t.Fatal(f)
	}
}

func TestNestedFlagMetadata(t *testing.T) {
	for _, d := range catalog().Commands {
		if !d.FlagsComplete {
			t.Fatalf("missing flag binding: %s", d.Name)
		}
		for _, child := range d.Children {
			if !child.FlagsComplete || len(child.Flags) == 0 {
				t.Fatalf("missing subcommand flags: %s %s", d.Name, child.Name)
			}
			flags := map[string]bool{}
			for _, f := range child.Flags {
				flags[f.Name] = true
			}
			if d.Name == "jobs" {
				if flags["key"] != (child.Name == "run") || flags["input-sha256"] != (child.Name == "run") {
					t.Fatalf("run-only flags leaked: %s", child.Name)
				}
				wantID := child.Name == "status" || child.Name == "result" || child.Name == "reconcile"
				if flags["id"] != wantID || flags["allow"] == (child.Name == "preflight") {
					t.Fatalf("incorrect action flags: %s", child.Name)
				}
			}
		}
	}
}

func TestHierarchicalHelp(t *testing.T) {
	for _, path := range [][]string{{"jobs"}, {"jobs", "run"}, {"evidence", "verify"}, {"inspect"}, {"commands"}} {
		var out, errs bytes.Buffer
		args := append([]string{"help"}, path...)
		if code := run(args, &out, &errs); code != 0 || !strings.Contains(out.String(), strings.Join(path, " ")) || errs.Len() != 0 {
			t.Fatalf("help %v failed: %d %s %s", path, code, out.String(), errs.String())
		}
	}
	for _, path := range [][]string{{"help", "unknown"}, {"help", "jobs", "unknown"}, {"help", "check", "extra"}, {"help", "jobs", "run", "extra"}} {
		var out, errs bytes.Buffer
		if code := run(path, &out, &errs); code != 2 || out.Len() != 0 {
			t.Fatalf("unknown help path accepted: %v", path)
		}
	}
}

func TestJobRepeatableInputMetadata(t *testing.T) {
	for _, command := range catalog().Commands {
		if command.Name != "jobs" {
			continue
		}
		for _, child := range command.Children {
			if child.Name == "preflight" {
				continue
			}
			found := false
			for _, f := range child.Flags {
				if f.Name == "input" {
					found = f.Repeatable && f.Type == "string"
				}
				if f.Name == "state-provider" {
					t.Fatal("experimental selector leaked to default CLI")
				}
			}
			if !found {
				t.Fatal("missing repeatable input metadata", child.Name)
			}
		}
	}
}

func TestLargeKnowledgeOptIn(t *testing.T) {
	for _, d := range catalog().Commands {
		found := false
		for _, f := range d.Flags {
			if f.Name == "large-knowledge" {
				found = true
				if f.Type != "bool" || f.Default != "false" {
					t.Fatal(f)
				}
			}
		}
		if found != (d.Name == "inspect" || d.Name == "serve") {
			t.Fatal(d.Name)
		}
	}
}
