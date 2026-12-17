package validation

import (
	"context"
	"fmt"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/blackwell-systems/bibliomatics/internal/asciidoc"
	"github.com/blackwell-systems/bibliomatics/internal/concepts"
	"github.com/blackwell-systems/bibliomatics/internal/document"
	"github.com/blackwell-systems/bibliomatics/internal/workspace"
)

// Manuscript uses Asciidoctor as the only structural authority. It returns
// false when a required document snapshot is unavailable. Callers must not
// evaluate document-dependent registries or publish partial dependency data.
func (c *Check) Manuscript(ctx context.Context, image string, attributes []string) bool {
	var plan document.DestinationPlan
	if c.Config.PlannedDestinations != "" {
		p, err := c.Root.Resolve("", c.Config.PlannedDestinations)
		if err != nil || !workspace.Regular(p) {
			c.integrity(c.Config.PlannedDestinations, "missing or unsafe destination plan")
			return false
		}
		plan, err = document.ReadDestinationPlan(p)
		if err != nil {
			c.integrity(c.Config.PlannedDestinations, err.Error())
			return false
		}
	}
	keys := make([]string, 0, len(c.Config.Attributes))
	for key := range c.Config.Attributes {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	args := make([]string, 0, len(keys)+len(attributes))
	for _, key := range keys {
		args = append(args, key+"="+c.Config.Attributes[key])
	}
	args = append(args, attributes...)
	// Limit the complete check, including cross-document reference traversal.
	ctx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	const maxDocuments = 256
	const maxTotalNodes = 500000
	const maxTotalInline = 1000000
	const maxTotalBytes = 256 << 20
	totalNodes, totalInline, totalBytes := 0, 0, 0
	snapshots := map[string]document.Document{}
	failures := map[string]error{}
	load := func(entry string) (document.Document, error) {
		if d, ok := snapshots[entry]; ok {
			return d, nil
		}
		if err, ok := failures[entry]; ok {
			return document.Document{}, err
		}
		if len(snapshots)+len(failures) >= maxDocuments {
			return document.Document{}, fmt.Errorf("document traversal limit exceeded (%d entries)", maxDocuments)
		}
		if err := ctx.Err(); err != nil {
			return document.Document{}, err
		}
		parseCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
		defer cancel()
		var d document.Document
		var err error
		if c.Snapshots != nil {
			var use asciidoc.SnapshotUse
			d, use, err = c.Snapshots.Parse(parseCtx, string(c.Root), entry, image, args)
			c.SnapshotUses = append(c.SnapshotUses, use)
		} else {
			d, err = asciidoc.Parse(parseCtx, string(c.Root), entry, image, args)
		}
		if err == nil {
			if len(d.Nodes) > maxTotalNodes-totalNodes || len(d.Inline) > maxTotalInline-totalInline || d.DecodedBytes() > maxTotalBytes-totalBytes {
				err = fmt.Errorf("aggregate document traversal size limit exceeded")
				d = document.Document{}
			} else {
				totalNodes += len(d.Nodes)
				totalInline += len(d.Inline)
				totalBytes += d.DecodedBytes()
			}
		}
		if err != nil {
			failures[entry] = err
		} else {
			plan.Apply(&d)
			snapshots[entry] = d
		}
		return d, err
	}
	for _, entry := range c.Config.Entries {
		p, err := c.Root.Resolve("", entry)
		if err != nil {
			c.integrity(entry, err.Error())
			return false
		}
		entry = c.relative(p)
		d, err := load(entry)
		if err != nil {
			c.integrity(entry, "parser failed: "+err.Error())
			return false
		}
		if c.Config.PlannedDestinations != "" {
			c.recordLocal(entry, c.Config.PlannedDestinations, entry)
		}
		c.consumeDocument(d)
		if !c.resolveReferences(d, load) {
			return false
		}
	}
	return true
}

func (c *Check) nodeLocation(d document.Document, n document.Node) string {
	p := n.Path
	if p == "" {
		p = d.Entry
	}
	if n.Line != nil {
		return fmt.Sprintf("%s:%d", p, *n.Line)
	}
	return p
}

func (c *Check) recordLocal(entry, name, where string) {
	p, err := c.Root.Resolve("", name)
	if err != nil {
		c.integrity(where, err.Error())
		return
	}
	if !workspace.Regular(p) {
		c.integrity(where, "missing local dependency "+name)
		return
	}
	c.record(entry, c.relative(p))
}

// Assets are resolved relative to the outer document directory, consistent
// with an HTML renderer that preserves that base. Other output layouts must
// explicitly declare their renderer dependencies.
func imagePath(entry, target, imagesdir string) (string, error) {
	if target == "" || strings.ContainsAny(target, "\\:#?\x00") || strings.ContainsAny(imagesdir, "\\:#?\x00") ||
		path.IsAbs(target) || path.IsAbs(imagesdir) {
		return "", fmt.Errorf("unsupported nonlocal or ambiguous image target " + target)
	}
	return path.Join(path.Dir(entry), imagesdir, target), nil
}

func (c *Check) imageDependency(d document.Document, target, imagesdir, where string) {
	c.referenceImage(d.Entry, d, target, imagesdir, where)
}

func stringAttr(m map[string]any, key string) string {
	s, _ := m[key].(string)
	return s
}

func (c *Check) parsedProse(where, source string) {
	for _, line := range strings.Split(source, "\n") {
		prose := proseIgnore.ReplaceAllString(line, "")
		if c.Config.Prose.NoEmDash && (strings.Contains(prose, "—") || emDash.MatchString(prose)) {
			c.add(where, "em dash in prose", "prose")
		}
		for _, term := range c.Config.Prose.Forbidden {
			if forbiddenPattern(term).MatchString(prose) {
				c.add(where, "forbidden prose term: "+term, "prose")
			}
		}
	}
}

func (c *Check) consumeDocument(d document.Document) {
	for _, n := range d.Nodes {
		if n.Kind == "section" && n.ID != "" {
			c.sections[n.ID] = true
		}
	}
	paths, err := d.IncludePaths()
	if err != nil {
		c.integrity(d.Entry, err.Error())
		return
	}
	for _, p := range paths {
		c.recordLocal(d.Entry, p, d.Entry)
		if p != d.Entry {
			c.exampleSources[p] = true
		}
		// Do not silently discard the old comment convention. This deliberately
		// conservative check rejects matching raw lines even in inactive blocks.
		if strings.HasSuffix(p, ".adoc") || strings.HasSuffix(p, ".asciidoc") {
			file, err := c.Root.Resolve("", p)
			if err != nil {
				c.integrity(p, err.Error())
				continue
			}
			src, err := lines(file)
			if err != nil {
				c.integrity(p, err.Error())
				continue
			}
			for i, line := range src {
				if conceptPattern.MatchString(strings.TrimSpace(line)) {
					c.integrity(fmt.Sprintf("%s:%d", p, i+1), "use booktool-defines/booktool-requires block attributes instead of concept comments")
				}
			}
		}
	}
	c.recordIncludedRegions(d)
	c.recordOptional(d.Entry, d)
	c.recordPlannedReferences(d)
	for _, finding := range d.Findings() {
		// Parser diagnostics are always hard findings. Explicit alt-text
		// presence checks remain an editorial policy.
		if strings.HasSuffix(finding, ": missing image alt text") || strings.HasSuffix(finding, ": missing inline image alt text") {
			c.add(d.Entry, finding, "alt-text")
		} else {
			c.integrity(d.Entry, finding)
		}
	}
	localIDs := map[string]bool{}
	for _, n := range d.Nodes {
		where := c.nodeLocation(d, n)
		if n.ID != "" {
			localIDs[n.ID] = true
			if first, ok := c.IDs[n.ID]; ok {
				c.add(where, "duplicate ID "+n.ID+"; first at "+first, "cross-reference")
			} else {
				c.IDs[n.ID] = where
			}
		}
		src := stringAttr(n.Attributes, "source")
		prose := stringAttr(n.Attributes, "prose_source")
		c.locations[where] = location{n.ID, src + prose}
		if n.Kind == "listing" || n.Kind == "literal" {
			role := stringAttr(n.Attributes, "role")
			if strings.Contains(" "+role+" ", " wrap ") {
				role = "role=wrap"
			}
			c.finishListing(strings.Split(src, "\n"), where, role)
		} else if prose != "" {
			c.parsedProse(where, prose)
		}
		if title := stringAttr(n.Attributes, "title_source"); title != "" {
			c.parsedProse(where, title)
		}
		if n.Kind == "image" {
			c.imageDependency(d, stringAttr(n.Attributes, "target"), stringAttr(n.Attributes, "imagesdir"), where)
		}
	}
	c.uses = append(c.uses, concepts.Events(d, c.nextPosition)...)
	c.nextPosition += len(d.Nodes)
	for _, id := range d.Anchors() {
		if localIDs[id] {
			continue
		}
		if first, ok := c.IDs[id]; ok {
			c.add(d.Entry, "duplicate ID "+id+"; first at "+first, "cross-reference")
		} else {
			c.IDs[id] = d.Entry
		}
	}
	for _, event := range d.Inline {
		where := c.nodeLocation(d, d.Nodes[event.Owner])
		switch event.Kind {
		case "xref":
			c.refs = append(c.refs, reference{stringAttr(event.Attributes, "refid"), where})
		case "image":
			c.imageDependency(d, event.Target, stringAttr(event.Attributes, "imagesdir"), where)
		}
	}
}

// recordIncludedRegions notes which tagged regions parsed includes select, so
// the tagged listing scope measures each region once. Selections using
// wildcards, negation or no tags count as including the whole source.
func (c *Check) recordIncludedRegions(d document.Document) {
	for _, e := range d.IncludeEvents {
		if e.State != "present" {
			continue
		}
		tags := ""
		for _, key := range []string{"tag", "tags"} {
			if v, ok := e.Selection[key].(string); ok && v != "" {
				tags = v
			}
		}
		if tags == "" || strings.ContainsAny(tags, "*!") {
			c.includedWhole[e.Path] = true
			continue
		}
		if c.includedTags[e.Path] == nil {
			c.includedTags[e.Path] = map[string]bool{}
		}
		for _, tag := range strings.FieldsFunc(tags, func(r rune) bool { return r == ';' || r == ',' }) {
			c.includedTags[e.Path][strings.TrimSpace(tag)] = true
		}
	}
}
