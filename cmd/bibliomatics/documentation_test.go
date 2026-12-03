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
	reference, err := os.ReadFile("../../docs/cli.md")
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

// Check ordinary relative Markdown links in the maintained navigation and
// architecture guides. External URLs and anchor existence are not verified.
func TestDocumentationNavigation(t *testing.T) {
	root := filepath.Join("..", "..")
	paths := []string{
		"README.md", "CONTRIBUTING.md", "SECURITY.md", "AGENTS.md", "ROADMAP.md",
		"docs/README.md", "docs/architecture.md", "docs/quickstart.md",
		"docs/inspection-quickstart.md", "docs/adoption.md", "docs/troubleshooting.md",
		"docs/installation.md", "docs/glossary.md", "docs/persistence-overview.md",
		"docs/documentation-roadmap.md", "docs/architecture-views.md", "docs/first-agent-workflow.md",
		"docs/demonstrations.md", "llms.txt", "HANDOFF.md",
		"examples/concept-dependencies/README.md", "assets/screenshots/README.md",
		"examples/api-reference/README.md", "examples/multi-language-book/README.md",
		"docs/documentation.md", "docs/shared-services.md", "docs/cli.md",
		"docs/agent-roadmap.md", "docs/execution-backends.md", "docs/name-migration.md", "docs/studio-roadmap.md", "docs/a0-acceptance.md",
		"docs/decisions/0001-mcp-sdk.md", "docs/security.md", "mcp/README.md", "docs/mcp-interoperability.md", "docs/mcp-clients.md", "docs/studio.md", "docs/studio-acceptance.md", "docs/controlled-verification.md", "docs/operator-jobs.md", "docs/parallel-execution.md",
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
