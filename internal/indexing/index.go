// Package indexing builds explicitly curated glossary and reference indexes.
package indexing

import (
	"fmt"
	"html"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/blackwell-systems/bibliomatics/internal/document"
)

type Concept struct {
	Term       *string `json:"term"`
	Definition *string `json:"definition"`
	DefinedAt  string  `json:"defined_at"`
}
type Subject struct {
	Term    string   `json:"term"`
	Anchors []string `json:"anchors"`
}
type Coverage struct {
	Kind    string  `json:"kind"`
	ID      string  `json:"id"`
	Section string  `json:"section"`
	Status  *string `json:"status"`
}
type GlossaryEntry struct {
	ID         string `json:"id"`
	Term       string `json:"term"`
	Definition string `json:"definition"`
	Anchor     string `json:"anchor"`
}
type APIEntry struct {
	ID     string  `json:"id"`
	Anchor string  `json:"anchor"`
	Status *string `json:"status"`
}
type Index struct {
	SchemaVersion int             `json:"schema_version"`
	Glossary      []GlossaryEntry `json:"glossary"`
	Subjects      []Subject       `json:"subjects"`
	Packages      []APIEntry      `json:"packages"`
	APIs          []APIEntry      `json:"apis"`
	Errors        []string        `json:"errors"`
}

var safeAnchor = regexp.MustCompile(`^[A-Za-z0-9_.:-]+$`)

func Build(doc document.Document, concepts map[string]Concept, subjects []Subject, coverage []Coverage) Index {
	out := Index{1, []GlossaryEntry{}, []Subject{}, []APIEntry{}, []APIEntry{}, []string{}}
	anchors := make(map[string]bool)
	for _, a := range doc.Anchors() {
		anchors[a] = true
	}
	valid := func(a, context string) bool {
		if !safeAnchor.MatchString(a) || !anchors[a] {
			out.Errors = append(out.Errors, fmt.Sprintf("%s: unknown or unsafe anchor %q", context, a))
			return false
		}
		return true
	}
	keys := make([]string, 0, len(concepts))
	for k := range concepts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	seen := []string{}
	duplicate := func(term string) bool {
		for _, prior := range seen {
			if strings.EqualFold(prior, term) {
				return true
			}
		}
		seen = append(seen, term)
		return false
	}
	for _, k := range keys {
		c := concepts[k]
		if c.Term == nil && c.Definition == nil {
			continue
		}
		if c.Term == nil || c.Definition == nil || strings.TrimSpace(*c.Term) == "" || strings.TrimSpace(*c.Definition) == "" {
			out.Errors = append(out.Errors, k+": glossary term and definition must both be nonempty strings")
			continue
		}
		if duplicate(*c.Term) {
			out.Errors = append(out.Errors, k+": duplicate glossary term "+*c.Term)
		}
		if valid(c.DefinedAt, k) {
			out.Glossary = append(out.Glossary, GlossaryEntry{k, *c.Term, *c.Definition, c.DefinedAt})
		}
	}
	seen = nil
	for _, row := range subjects {
		if strings.TrimSpace(row.Term) == "" || len(row.Anchors) == 0 {
			out.Errors = append(out.Errors, "subject index row needs term and nonempty anchors")
			continue
		}
		if duplicate(row.Term) {
			out.Errors = append(out.Errors, "duplicate subject term "+row.Term)
		}
		refs := []string{}
		for _, a := range row.Anchors {
			if valid(a, row.Term) {
				refs = append(refs, a)
			}
		}
		sort.Strings(refs)
		refs = slices.Compact(refs)
		if len(refs) > 0 {
			out.Subjects = append(out.Subjects, Subject{row.Term, refs})
		}
	}
	ids := make(map[string]bool)
	for _, row := range coverage {
		if row.ID == "" || ids[row.ID] {
			out.Errors = append(out.Errors, fmt.Sprintf("invalid or duplicate API index ID %q", row.ID))
			continue
		}
		ids[row.ID] = true
		if row.Status != nil && *row.Status == "excluded" {
			continue
		}
		if valid(row.Section, row.ID) {
			entry := APIEntry{row.ID, row.Section, row.Status}
			if row.Kind == "package" || row.Kind == "module" || row.Kind == "namespace" {
				out.Packages = append(out.Packages, entry)
			} else {
				out.APIs = append(out.APIs, entry)
			}
		}
	}
	sort.Slice(out.Glossary, func(i, j int) bool {
		a, b := strings.ToLower(out.Glossary[i].Term), strings.ToLower(out.Glossary[j].Term)
		if a == b {
			return out.Glossary[i].ID < out.Glossary[j].ID
		}
		return a < b
	})
	sort.SliceStable(out.Subjects, func(i, j int) bool {
		return strings.ToLower(out.Subjects[i].Term) < strings.ToLower(out.Subjects[j].Term)
	})
	sort.Slice(out.Packages, func(i, j int) bool { return out.Packages[i].ID < out.Packages[j].ID })
	sort.Slice(out.APIs, func(i, j int) bool { return out.APIs[i].ID < out.APIs[j].ID })
	return out
}

// literal renders index text inside an AsciiDoc passthrough. Characters with
// AsciiDoc meaning inside the macro, brackets and the plus used by passthrough
// syntax, are encoded as character references; line breaks are rejected.
func literal(text string) (string, error) {
	if strings.ContainsAny(text, "\r\n") {
		return "", fmt.Errorf("index text contains unsupported line break: %q", text)
	}
	return "pass:q[" + strings.NewReplacer("[", "&#91;", "]", "&#93;", "+", "&#43;").Replace(html.EscapeString(text)) + "]", nil
}
func (idx Index) AsciiDoc() (string, error) {
	if len(idx.Errors) != 0 {
		return "", fmt.Errorf("cannot render index with findings")
	}
	var out strings.Builder
	out.WriteString("// Generated by booktool. Do not edit.\n\n== Glossary\n\n")
	for _, row := range idx.Glossary {
		term, err := literal(row.Term)
		if err != nil {
			return "", err
		}
		def, err := literal(row.Definition)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&out, "%s:: %s See <<%s>>.\n\n", term, def, row.Anchor)
	}
	out.WriteString("\n== Subject index\n\n")
	for _, row := range idx.Subjects {
		term, err := literal(row.Term)
		if err != nil {
			return "", err
		}
		links := []string{}
		for _, a := range row.Anchors {
			links = append(links, "<<"+a+">>")
		}
		fmt.Fprintf(&out, "* %s: %s\n", term, strings.Join(links, ", "))
	}
	for _, group := range []struct {
		title string
		rows  []APIEntry
	}{{"Package index", idx.Packages}, {"API index", idx.APIs}} {
		fmt.Fprintf(&out, "\n== %s\n\n", group.title)
		for _, row := range group.rows {
			name, err := literal(row.ID)
			if err != nil {
				return "", err
			}
			fmt.Fprintf(&out, "* %s: <<%s>>\n", name, row.Anchor)
		}
	}
	out.WriteString("\n")
	return out.String(), nil
}
