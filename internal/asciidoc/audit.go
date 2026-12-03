package asciidoc

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/blackwell-systems/technical-book-toolkit/internal/document"
	"github.com/blackwell-systems/technical-book-toolkit/internal/workspace"
)

type AuditReport struct {
	Entry                 string         `json:"entry"`
	Attributes            []string       `json:"attributes"`
	Image                 string         `json:"image"`
	NodesByKind           map[string]int `json:"nodes_by_kind"`
	AnchorCount           int            `json:"anchor_count"`
	DiagnosticsBySeverity map[string]int `json:"diagnostics_by_severity"`
	Findings              []string       `json:"findings"`
	Scope                 string         `json:"scope"`
}

func auditCommand(root, extractor, image, entry string, attributes []string) ([]string, error) {
	if os.Getuid() < 0 || os.Getgid() < 0 {
		return nil, fmt.Errorf("Docker audit requires a POSIX host")
	}
	if strings.Contains(root, ",") || strings.Contains(extractor, ",") {
		return nil, fmt.Errorf("mount paths must not contain commas")
	}
	if image == "" || strings.HasPrefix(image, "-") {
		return nil, fmt.Errorf("invalid local parser image")
	}
	args := []string{"docker", "run", "--rm", "--pull=never", "--network=none", "--read-only", "--tmpfs", "/tmp:rw,nosuid,nodev", "--cap-drop=ALL", "--security-opt=no-new-privileges", "--user", fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid()), "--env", "HOME=/tmp", "--mount", "type=bind,source=" + root + ",target=/book,readonly", "--mount", "type=bind,source=" + extractor + ",target=/extractor.rb,readonly", "--entrypoint", "ruby", image, "/extractor.rb", "/book", entry}
	for _, a := range attributes {
		args = append(args, "--attribute", a)
	}
	return args, nil
}
func summarize(d document.Document, image string, attributes []string) AuditReport {
	r := AuditReport{Entry: d.Entry, Attributes: append([]string{}, attributes...), Image: image, NodesByKind: map[string]int{}, AnchorCount: len(d.Anchors()), DiagnosticsBySeverity: map[string]int{}, Findings: d.Findings(), Scope: "structural extraction only; not render, scanner parity, or migration certification"}
	for _, n := range d.Nodes {
		r.NodesByKind[n.Kind]++
	}
	for _, v := range d.Diagnostics {
		r.DiagnosticsBySeverity[v.Severity]++
	}
	return r
}

// Parse runs only the embedded parser on an already prepared, disposable,
// trusted checkout. It does not execute example or manuscript build commands.
func Parse(ctx context.Context, rootName, entry, image string, attributes []string) (document.Document, error) {
	root, e := workspace.Open(rootName)
	if e != nil {
		return document.Document{}, e
	}
	p, e := root.Resolve("", entry)
	if e != nil {
		return document.Document{}, e
	}
	if !workspace.Regular(p) {
		return document.Document{}, fmt.Errorf("entry must be a regular file within the checkout")
	}
	entry, e = root.Relative(p)
	if e != nil {
		return document.Document{}, e
	}
	temp, e := os.MkdirTemp("", "booktool-audit-")
	if e != nil {
		return document.Document{}, e
	}
	defer os.RemoveAll(temp)
	temp, e = filepath.EvalSymlinks(temp)
	if e != nil {
		return document.Document{}, e
	}
	assets := filepath.Join(temp, "assets")
	if e = ExtractAssets(assets); e != nil {
		return document.Document{}, e
	}
	argv, e := auditCommand(string(root), filepath.Join(assets, "asciidoc_ast.rb"), image, entry, attributes)
	if e != nil {
		return document.Document{}, e
	}
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	// Keep stderr separate from the document JSON.
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, e := cmd.Output()
	if e != nil {
		return document.Document{}, fmt.Errorf("parser failed: %w: %s", e, stderr.String())
	}
	d, e := document.Decode(out)
	if e != nil {
		return document.Document{}, e
	}
	if d.Entry != entry {
		return document.Document{}, fmt.Errorf("parser returned unexpected entry %q", d.Entry)
	}
	return d, nil
}

func Audit(ctx context.Context, rootName, entry, image string, attributes []string) (AuditReport, error) {
	d, err := Parse(ctx, rootName, entry, image, attributes)
	if err != nil {
		return AuditReport{}, err
	}
	return summarize(d, image, attributes), nil
}
