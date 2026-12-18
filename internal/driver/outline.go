package driver

// tocEntry is one item of the viewer's table of contents
// (coreViewer.getTOC()): the id of its destination element, its title and
// the items nested under it.
type tocEntry struct {
	ID       string     `json:"id"`
	Title    string     `json:"title"`
	Children []tocEntry `json:"children"`
}

// outlineItem is a table of contents entry placed in the document outline
// (ISO 32000-1 12.3.3) with the object number reserved for it.
type outlineItem struct {
	title, dest string
	ref         pdfRef
	kids        []*outlineItem
	descendants int // items at every level below this one
}

// writeOutline adds the document outline for the entries and returns its
// outline dictionary. Object numbers are reserved before any item is
// written: the outline dictionary first, then each group of siblings in
// turn, a group before the groups nested in it, depth first. Every item is
// open, so each /Count is the number of items below it.
func writeOutline(edit *update, entries []tocEntry) pdfRef {
	outlines := edit.add(nil)
	top := reserveOutline(edit, entries)
	writeOutlineItems(edit, top, outlines)
	all := 0
	for _, it := range top {
		all += 1 + it.descendants
	}
	d := newDict()
	d.set("First", top[0].ref)
	d.set("Last", top[len(top)-1].ref)
	d.set("Count", all)
	edit.put(outlines.num, d)
	return outlines
}

// reserveOutline numbers one group of siblings and then, member by member,
// the groups below them.
func reserveOutline(edit *update, entries []tocEntry) []*outlineItem {
	group := make([]*outlineItem, len(entries))
	for i, e := range entries {
		group[i] = &outlineItem{title: e.Title, dest: e.ID, ref: edit.add(nil)}
	}
	for i, it := range group {
		it.kids = reserveOutline(edit, entries[i].Children)
		for _, k := range it.kids {
			it.descendants += 1 + k.descendants
		}
	}
	return group
}

// writeOutlineItems writes a group of sibling outline items (Table 153):
// title, a named destination, the parent, the neighbouring siblings and,
// for an item with children, the first and last child and the count.
func writeOutlineItems(edit *update, group []*outlineItem, parent pdfRef) {
	for i, it := range group {
		d := newDict()
		d.set("Title", textString(it.title))
		d.set("Dest", pdfName(it.dest))
		d.set("Parent", parent)
		if i > 0 {
			d.set("Prev", group[i-1].ref)
		}
		if i < len(group)-1 {
			d.set("Next", group[i+1].ref)
		}
		if n := len(it.kids); n > 0 {
			d.set("First", it.kids[0].ref)
			d.set("Last", it.kids[n-1].ref)
			d.set("Count", it.descendants)
			writeOutlineItems(edit, it.kids, it.ref)
		}
		edit.put(it.ref.num, d)
	}
}
