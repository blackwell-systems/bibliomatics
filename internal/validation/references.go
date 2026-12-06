package validation

import (
	"fmt"
	"os"
	"path"
	"strings"

	"github.com/blackwell-systems/bibliomatics/internal/document"
	"github.com/blackwell-systems/bibliomatics/internal/workspace"
)

// recordOptional tracks a missing, root-confined input as an invalidation
// dependency, not as consumed source or an example-manifest requirement.
func (c *Check) recordOptional(owner string, d document.Document) {
	for _, name := range d.MissingOptional {
		p, err := c.Root.Resolve("", name)
		if err != nil {
			c.integrity(d.Entry, err.Error())
			continue
		}
		if _, err = os.Lstat(p); !os.IsNotExist(err) {
			c.integrity(d.Entry, "optional include changed during verification: "+name)
			continue
		}
		if c.Optional[owner] == nil {
			c.Optional[owner] = map[string]bool{}
		}
		c.Optional[owner][name] = true
		c.record(owner, name)
	}
}

// referenceTarget supports Asciidoctor's default source-to-HTML mapping.
// Reject arbitrary HTML paths and custom output mappings instead of guessing.
func referenceTarget(entry string, event document.Inline) (string, string, error) {
	ref := stringAttr(event.Attributes, "refid")
	rendered := stringAttr(event.Attributes, "path")
	stem, fragment, _ := strings.Cut(ref, "#")
	if stem == "" || strings.ContainsAny(stem, "\\:#?%\x00") || path.IsAbs(stem) ||
		rendered != stem+".html" {
		return "", "", fmt.Errorf("unsupported interdocument reference mapping: %s", event.Target)
	}
	target := path.Join(path.Dir(entry), stem+".adoc")
	if target == ".." || strings.HasPrefix(target, "../") {
		return "", "", fmt.Errorf("interdocument reference escapes book root: %s", event.Target)
	}
	return target, fragment, nil
}

type documentLoader func(string) (document.Document, error)

// resolveReferences visits the reachable graph once per primary entry.
// Target documents have their own anchor namespaces and do not contribute
// editorial declarations to the primary entry's registry/order.
func (c *Check) resolveReferences(primary document.Document, load documentLoader) bool {
	available := true
	visited := map[string]bool{}
	anchorSets := map[string]map[string]bool{}
	hasAnchor := func(d document.Document, anchor string) bool {
		set, ok := anchorSets[d.Entry]
		if !ok {
			set = map[string]bool{}
			for _, id := range d.Anchors() {
				set[id] = true
			}
			anchorSets[d.Entry] = set
		}
		return set[anchor]
	}
	var walk func(document.Document)
	walk = func(d document.Document) {
		if visited[d.Entry] {
			return
		}
		visited[d.Entry] = true
		if d.Entry != primary.Entry {
			paths, err := d.IncludePaths()
			if err != nil {
				c.integrity(d.Entry, err.Error())
				return
			}
			for _, p := range paths {
				c.recordLocal(primary.Entry, p, d.Entry)
			}
			c.recordOptional(primary.Entry, d)
			c.recordPlannedReferences(d)
			for _, finding := range d.Findings() {
				c.integrity(d.Entry, finding)
			}
			// Reuse the image path rule, recording the result for the primary.
			for _, n := range d.Nodes {
				if n.Kind == "image" {
					c.referenceImage(primary.Entry, d, stringAttr(n.Attributes, "target"), stringAttr(n.Attributes, "imagesdir"), c.nodeLocation(d, n))
				}
			}
			for _, event := range d.Inline {
				if event.Kind == "image" {
					c.referenceImage(primary.Entry, d, event.Target, stringAttr(event.Attributes, "imagesdir"), c.nodeLocation(d, d.Nodes[event.Owner]))
				}
			}
		}
		for _, event := range d.Inline {
			if event.Kind != "xref" || stringAttr(event.Attributes, "path") == "" {
				continue
			}
			where := c.nodeLocation(d, d.Nodes[event.Owner])
			target, anchor, err := referenceTarget(d.Entry, event)
			if err != nil {
				c.add(where, err.Error(), "cross-reference")
				continue
			}
			p, err := c.Root.Resolve("", target)
			if err != nil || !workspace.Regular(p) {
				c.add(where, "missing or unsafe interdocument target "+target, "cross-reference")
				continue
			}
			next, err := load(target)
			if err != nil {
				c.integrity(where, "interdocument parser failed: "+err.Error())
				available = false
				return
			}
			if anchor != "" && !hasAnchor(next, anchor) {
				c.add(where, "unresolved interdocument anchor "+target+"#"+anchor, "cross-reference")
			}
			walk(next)
			if !available {
				return
			}
		}
	}
	walk(primary)
	return available
}

func (c *Check) referenceImage(owner string, d document.Document, target, imagesdir, where string) {
	if name, err := imagePath(d.Entry, target, imagesdir); err != nil {
		c.integrity(where, err.Error())
	} else {
		c.recordLocal(owner, name, where)
	}
}
