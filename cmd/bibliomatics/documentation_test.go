package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Keep the public command table aligned with actual CLI help.
func TestCLICommandTable(t *testing.T) {
	reference, err := os.ReadFile("../../docs/reference/cli.md")
	if err != nil {
		t.Fatal(err)
	}
	var help bytes.Buffer
	if code := run([]string{"--help"}, &help, &help); code != 0 {
		t.Fatal(code)
	}
	usage := regexp.MustCompile(`Usage: bibliomatics <([^>]+)>`).FindStringSubmatch(help.String())
	if len(usage) != 2 {
		t.Fatal("CLI usage format changed; review documentation test")
	}
	documented := map[string]bool{}
	for _, match := range regexp.MustCompile("(?m)^\\| `([a-z-]+)` \\|").FindAllStringSubmatch(string(reference), -1) {
		documented[match[1]] = true
	}
	for _, command := range strings.Split(usage[1], "|") {
		if !documented[command] {
			t.Errorf("command %q missing from CLI reference command table", command)
		}
		delete(documented, command)
	}
	for command := range documented {
		t.Errorf("CLI reference documents unknown command %q", command)
	}
}

// Check ordinary relative Markdown links across maintained docs and examples.
// External URLs, Markdown reference-style links and anchor existence are not verified.
func TestDocumentationNavigation(t *testing.T) {
	root := filepath.Join("..", "..")
	paths := []string{"README.md", "CONTRIBUTING.md", "SECURITY.md", "AGENTS.md", "ROADMAP.md", "HANDOFF.md", "llms.txt", "mcp/README.md", "assets/screenshots/README.md"}
	for _, dir := range []string{"docs", "examples"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, entry os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				if entry.Name() == "node_modules" || entry.Name() == "build" || strings.HasPrefix(entry.Name(), ".") {
					return filepath.SkipDir
				}
				return nil
			}
			if filepath.Ext(path) == ".md" {
				rel, err := filepath.Rel(root, path)
				if err != nil {
					return err
				}
				paths = append(paths, filepath.ToSlash(rel))
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	link := regexp.MustCompile(`\]\(([^\s()]+)\)`)
	for _, name := range paths {
		t.Run(name, func(t *testing.T) {
			filename := filepath.Join(root, filepath.FromSlash(name))
			b, err := os.ReadFile(filename)
			if err != nil {
				t.Fatal(err)
			}
			fenced := false
			for _, line := range strings.Split(string(b), "\n") {
				if strings.HasPrefix(strings.TrimSpace(line), "```") {
					fenced = !fenced
					continue
				}
				if fenced {
					continue
				}
				for _, match := range link.FindAllStringSubmatch(line, -1) {
					target, _, _ := strings.Cut(match[1], "#")
					if target == "" || strings.Contains(target, ":") || strings.HasPrefix(target, "/") {
						continue
					}
					p := filepath.Join(filepath.Dir(filename), filepath.FromSlash(target))
					if _, err := os.Stat(p); err != nil {
						t.Errorf("broken relative link %q: %v", match[1], err)
					}
				}
			}
		})
	}
}
