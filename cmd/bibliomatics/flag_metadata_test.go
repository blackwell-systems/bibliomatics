package main

import "testing"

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
