package document

import "testing"

func TestSectionIndex(t *testing.T) {
	d := referenceFixture(t)
	d.Nodes = append(d.Nodes, Node{Kind: "paragraph", ID: "intro", Path: "book.adoc", Line: line(9), Parent: parent(0)})
	x := d.NewSectionIndex()
	for anchor, want := range map[string][2]any{
		"details":      {3, AnchorResolved},
		"inline-term":  {3, AnchorResolved},
		"preface-note": {-1, AnchorOutsideSection},
		"catalog-only": {-1, AnchorUnlocated},
		"intro":        {-1, AnchorAmbiguous},
		"absent":       {-1, AnchorMissing},
		"":             {-1, AnchorMissing},
	} {
		node, state := x.SectionOfAnchor(anchor)
		if node != want[0].(int) || state != want[1].(string) {
			t.Errorf("%q: got %d %s, want %v", anchor, node, state, want)
		}
	}
	if x.SectionOfNode(1) != 0 || x.SectionOfNode(5) != -1 || x.SectionOfNode(-1) != -1 || x.SectionOfNode(99) != -1 {
		t.Fatal("node enclosure")
	}
}
