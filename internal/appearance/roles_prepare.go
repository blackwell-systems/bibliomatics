package appearance

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// Before the role contract compares the appearances' stylesheets, two
// differences that cannot change any printed page are reconciled:
//
//   - inert custom properties, declared (in some or all appearances, with
//     any value) but never referenced by name anywhere else in any
//     stylesheet or in the HTML, are removed and reported;
//   - a page background, an `@page` rule whose only declaration is
//     `background-color` with a color literal, present in some appearances
//     and absent in others, is added to the others with its initial value
//     `transparent` when nothing else in them paints the page background,
//     and reported.

// IgnoredProperty is an inert custom property the contract removed.
type IgnoredProperty struct {
	Sheet    string `json:"sheet"`
	Property string `json:"property"`
	// Values holds the declared value in each appearance ("" where absent;
	// several declarations are joined with " | ").
	Values []string `json:"values"`
}

// MaterializedRule is a page background rule added, with its initial value,
// to the appearances that lack it.
type MaterializedRule struct {
	Sheet    string   `json:"sheet"`
	Rule     string   `json:"rule"`
	Property string   `json:"property"`
	AddedTo  []string `json:"added_to"`
}

var customName = regexp.MustCompile(`--[A-Za-z0-9_-]+`)

// customReferences counts, per custom property name, its occurrences in
// text that are not the name of one of its declarations.
func customReferences(text string, counts map[string]int) error {
	spans, err := declarationSpans(text)
	if err != nil {
		return refuse("%v", err)
	}
	names := map[int]bool{}
	for _, d := range spans {
		if strings.HasPrefix(d.property, "--") {
			if i := strings.Index(text[d.nameStart:d.start], d.property); i >= 0 {
				names[d.nameStart+i] = true
			}
		}
	}
	// Mentions inside comments are not references.
	blank, err := blankComments(text)
	if err != nil {
		return refuse("%v", err)
	}
	for _, m := range customName.FindAllStringIndex(blank, -1) {
		if m[0] > 0 && isNameChar(blank[m[0]-1]) {
			continue
		}
		if !names[m[0]] {
			counts[blank[m[0]:m[1]]]++
		}
	}
	return nil
}

// removeDeclarations deletes the declarations of the given properties.
func removeDeclarations(text string, props map[string]bool) (string, error) {
	spans, err := declarationSpans(text)
	if err != nil {
		return "", refuse("%v", err)
	}
	var b strings.Builder
	at := 0
	for _, d := range spans {
		if !props[d.property] {
			continue
		}
		b.WriteString(text[at:d.nameStart])
		at = d.end
		if d.end < len(text) && text[d.end] == ';' {
			at++
		}
	}
	b.WriteString(text[at:])
	return b.String(), nil
}

// canonicalEnds returns the offset in text where each statement of its
// cssSkeleton ends: after every top-level {, after every nonempty ; and, for
// a declaration ended by } without ;, before and after that }.
func canonicalEnds(text string) []int {
	var out []int
	start := 0
	for _, e := range statementEnds(text) {
		seg := strings.TrimSpace(stripCSSComments(text[start : e-1]))
		switch text[e-1] {
		case '{':
			out = append(out, e)
		case ';':
			if seg != "" {
				out = append(out, e)
			}
		case '}':
			if seg != "" {
				out = append(out, e-1)
			}
			out = append(out, e)
		}
		start = e
	}
	return out
}

// statementEnds returns the offset just after each top-level statement
// terminator ({, ; or }) of text, as cssSkeleton splits it.
func statementEnds(text string) []int {
	var out []int
	paren := 0
	for i := 0; i < len(text); i++ {
		switch c := text[i]; c {
		case '"', '\'':
			i = stringEnd(text, i)
		case '/':
			if i+1 < len(text) && text[i+1] == '*' {
				if j := strings.Index(text[i+2:], "*/"); j >= 0 {
					i += j + 3
				} else {
					i = len(text)
				}
			}
		case '(':
			paren++
		case ')':
			if paren > 0 {
				paren--
			}
		case '{', '}', ';':
			if paren == 0 {
				out = append(out, i+1)
			}
		}
	}
	return out
}

var pageBackgroundRule = regexp.MustCompile(`(?is)@page\s*\{\s*background-color\s*:\s*([^;{}]+?)\s*;?\s*\}`)

type pageRule struct {
	start, end int    // in the text
	after      int    // statements of the text without page rules before it
	value      string // the color as written
	text       string
}

// pageBackgrounds finds the page background rules of a sheet and returns
// them with the text without them.
func pageBackgrounds(text string) ([]pageRule, string) {
	var rules []pageRule
	var b strings.Builder
	at := 0
	// Match on a copy with comments blanked, so a comment inside or around
	// the rule neither hides nor fakes one.
	blank, err := blankComments(text)
	if err != nil {
		return nil, text
	}
	for _, m := range pageBackgroundRule.FindAllStringSubmatchIndex(blank, -1) {
		// Only a top-level rule (not inside another block or a string).
		ends := statementEnds(text[:m[0]])
		depth := 0
		for _, e := range ends {
			switch text[e-1] {
			case '{':
				depth++
			case '}':
				depth--
			}
		}
		if depth != 0 {
			continue
		}
		b.WriteString(text[at:m[0]])
		reduced := b.String()
		rules = append(rules, pageRule{start: m[0], end: m[1], after: len(canonicalEnds(reduced)),
			value: strings.TrimSpace(blank[m[2]:m[3]]), text: text[m[0]:m[1]]})
		at = m[1]
	}
	b.WriteString(text[at:])
	return rules, b.String()
}

// pageBackgroundElsewhere reports whether a sheet paints the page
// background in any other @page rule.
func pageBackgroundElsewhere(text string) (bool, error) {
	rules, err := ParseCSS(text)
	if err != nil {
		return false, err
	}
	for _, r := range rules {
		inPage := false
		for _, c := range r.Context {
			if strings.HasPrefix(strings.ToLower(c), "@page") {
				inPage = true
			}
		}
		if !inPage {
			continue
		}
		for _, d := range r.Decls {
			if d.Property == "background" || d.Property == "background-color" {
				return true, nil
			}
		}
	}
	return false, nil
}

// prepareRoleSheets returns copies of docs with inert custom properties
// removed and page background rules materialized.
func prepareRoleSheets(docs []*Document, names []string) ([]*Document, []IgnoredProperty, []MaterializedRule, error) {
	// Inert custom properties: references counted over every sheet and the
	// HTML of every appearance.
	refs := map[string]int{}
	declared := map[string]bool{}
	for _, d := range docs {
		for _, sh := range d.Sheets {
			if err := customReferences(sh.Text, refs); err != nil {
				return nil, nil, nil, err
			}
			spans, err := declarationSpans(sh.Text)
			if err != nil {
				return nil, nil, nil, refuse("%v", err)
			}
			for _, sp := range spans {
				if strings.HasPrefix(sp.property, "--") {
					declared[sp.property] = true
				}
			}
		}
		for _, m := range customName.FindAllString(d.HTML, -1) {
			refs[m]++
		}
	}
	inert := map[string]bool{}
	for name := range declared {
		if refs[name] == 0 {
			inert[name] = true
		}
	}
	out := make([]*Document, len(docs))
	for i, d := range docs {
		c := *d
		c.Sheets = append([]Sheet{}, d.Sheets...)
		out[i] = &c
	}
	var ignored []IgnoredProperty
	if len(inert) > 0 {
		for si := range docs[0].Sheets {
			found := map[string][]string{}
			for di, d := range docs {
				spans, err := declarationSpans(d.Sheets[si].Text)
				if err != nil {
					return nil, nil, nil, refuse("%v", err)
				}
				for _, sp := range spans {
					if inert[sp.property] {
						if found[sp.property] == nil {
							found[sp.property] = make([]string, len(docs))
						}
						v := strings.TrimSpace(stripCSSComments(d.Sheets[si].Text[sp.start:sp.end]))
						if found[sp.property][di] != "" {
							v = found[sp.property][di] + " | " + v
						}
						found[sp.property][di] = v
					}
				}
				text, err := removeDeclarations(d.Sheets[si].Text, inert)
				if err != nil {
					return nil, nil, nil, err
				}
				out[di].Sheets[si].Text = text
			}
			var props []string
			for p := range found {
				props = append(props, p)
			}
			sort.Strings(props)
			for _, p := range props {
				ignored = append(ignored, IgnoredProperty{Sheet: docs[0].Sheets[si].Href, Property: p, Values: found[p]})
			}
		}
	}
	// Page background rules.
	var materialized []MaterializedRule
	for si := range docs[0].Sheets {
		type slot struct {
			after int
			nth   int
		}
		per := make([][]pageRule, len(docs))
		reduced := make([]string, len(docs))
		union := map[slot]pageRule{}
		var order []slot
		for di, d := range out {
			per[di], reduced[di] = pageBackgrounds(d.Sheets[si].Text)
			seen := map[int]int{}
			for _, r := range per[di] {
				k := slot{r.after, seen[r.after]}
				seen[r.after]++
				if _, ok := union[k]; !ok {
					union[k] = r
					order = append(order, k)
				}
			}
		}
		if len(order) == 0 {
			continue
		}
		missing := false
		for di := range out {
			if len(per[di]) != len(order) {
				missing = true
			}
		}
		if !missing {
			continue
		}
		sort.SliceStable(order, func(a, b int) bool {
			if order[a].after != order[b].after {
				return order[a].after < order[b].after
			}
			return order[a].nth < order[b].nth
		})
		added := map[slot][]string{}
		for di := range out {
			have := map[slot]pageRule{}
			seen := map[int]int{}
			for _, r := range per[di] {
				k := slot{r.after, seen[r.after]}
				seen[r.after]++
				have[k] = r
			}
			if len(have) == len(order) {
				continue
			}
			if elsewhere, err := pageBackgroundElsewhere(reduced[di]); err != nil {
				return nil, nil, nil, refuse("%s: %v", docs[0].Sheets[si].Href, err)
			} else if elsewhere {
				return nil, nil, nil, refuse("%s: a page background rule is absent in %s, which paints the page background in another @page rule; "+
					"declare the same @page background-color rule in every appearance", docs[0].Sheets[si].Href, names[di])
			}
			ends := canonicalEnds(reduced[di])
			var b strings.Builder
			at := 0
			for _, k := range order {
				pos := 0
				if k.after > 0 {
					if k.after > len(ends) {
						return nil, nil, nil, refuse("%s: page background rules are placed differently in %s", docs[0].Sheets[si].Href, names[di])
					}
					pos = ends[k.after-1]
				}
				r, ok := have[k]
				text := r.text
				if !ok {
					t := union[k]
					if _, isColor := Canonical(t.value); !isColor {
						return nil, nil, nil, refuse("%s: %s sets the page background to %q and %s does not set it; the role contract "+
							"can supply only the initial value for a color literal: declare `@page { background-color: ... }` "+
							"in every appearance (transparent where there is none)", docs[0].Sheets[si].Href, otherThan(names, per, k.after), t.value, names[di])
					}
					text = "@page { background-color: transparent; }"
					added[k] = append(added[k], names[di])
				}
				b.WriteString(reduced[di][at:pos])
				b.WriteString(text)
				at = pos
			}
			b.WriteString(reduced[di][at:])
			out[di].Sheets[si].Text = b.String()
		}
		for _, k := range order {
			if len(added[k]) > 0 {
				materialized = append(materialized, MaterializedRule{Sheet: docs[0].Sheets[si].Href,
					Rule: cssSkeleton(union[k].text), Property: "background-color", AddedTo: added[k]})
			}
		}
	}
	return out, ignored, materialized, nil
}

// otherThan names an appearance that has a page background rule at a slot.
func otherThan(names []string, per [][]pageRule, after int) string {
	for di, rules := range per {
		for _, r := range rules {
			if r.after == after {
				return names[di]
			}
		}
	}
	return fmt.Sprint(names)
}
