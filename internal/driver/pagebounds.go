package driver

import (
	"fmt"
	"math"
)

// pageLeaf is a page object of the page tree (ISO 32000-1 7.7.3) with the
// page tree nodes above it, from the root down to its parent.
type pageLeaf struct {
	ref       pdfRef
	dict      *pdfDict
	ancestors []pdfRef
}

// maxPageTreeDepth bounds the page tree walk against reference cycles.
const maxPageTreeDepth = 64

// pageLeaves lists the document's pages in page order.
func pageLeaves(doc *document, catalog *pdfDict) ([]pageLeaf, error) {
	top, ok := catalog.vals["Pages"].(pdfRef)
	if !ok {
		return nil, fmt.Errorf("catalog without /Pages reference")
	}
	var leaves []pageLeaf
	var visit func(node pdfRef, above []pdfRef) error
	visit = func(node pdfRef, above []pdfRef) error {
		if len(above) > maxPageTreeDepth {
			return fmt.Errorf("page tree too deep")
		}
		d, err := doc.dict(node)
		if err != nil {
			return err
		}
		switch d.vals["Type"] {
		case pdfName("Page"):
			leaves = append(leaves, pageLeaf{ref: node, dict: d, ancestors: above})
			return nil
		case pdfName("Pages"):
		default:
			return fmt.Errorf("unexpected page tree node")
		}
		kids, ok := d.vals["Kids"].(pdfArray)
		if !ok {
			return fmt.Errorf("pages node without kids")
		}
		path := append(above[:len(above):len(above)], node)
		for _, k := range kids {
			child, ok := k.(pdfRef)
			if !ok {
				return fmt.Errorf("inline page objects are not supported")
			}
			if err := visit(child, path); err != nil {
				return err
			}
		}
		return nil
	}
	return leaves, visit(top, nil)
}

// dropPage takes a page out of the page tree (7.7.3.2): its parent no
// longer lists it in /Kids, and every node above it counts one leaf fewer.
// The page object itself stays in the file, unreferenced.
func dropPage(doc *document, edit *update, page pageLeaf) error {
	for depth, ref := range page.ancestors {
		old, err := doc.dict(ref)
		if err != nil {
			return err
		}
		node := old.clone()
		if n, ok := node.vals["Count"].(int); ok {
			node.set("Count", n-1)
		}
		if depth == len(page.ancestors)-1 {
			kids, ok := node.vals["Kids"].(pdfArray)
			if !ok {
				return fmt.Errorf("pages node without kids")
			}
			var rest pdfArray
			for _, k := range kids {
				if k != page.ref {
					rest = append(rest, k)
				}
			}
			node.set("Kids", rest)
		}
		edit.put(ref.num, node)
	}
	return nil
}

// rect is a PDF rectangle (7.9.5): lower-left and upper-right corners.
type rect struct{ llx, lly, urx, ury float64 }

// inset moves every edge of r inwards by d.
func (r rect) inset(d float64) rect {
	return rect{r.llx + d, r.lly + d, r.urx - d, r.ury - d}
}

// array writes r as a PDF array. Coordinates are stored in single
// precision: a whole number that single precision holds exactly is written
// as an integer, anything else as a single-precision real.
func (r rect) array() pdfArray {
	out := make(pdfArray, 0, 4)
	for _, v := range [4]float64{r.llx, r.lly, r.urx, r.ury} {
		if math.Abs(v) < 1e9 && v == math.Trunc(v) && float64(float32(v)) == v {
			out = append(out, int(v))
		} else {
			out = append(out, real32(v))
		}
	}
	return out
}

// usable reports whether the viewer measured the page completely.
func (s PageSize) usable() bool {
	return s.Width != 0 && s.Height != 0 && !math.IsNaN(s.Width) && !math.IsNaN(s.Height) &&
		s.BleedInset != nil && s.Bleed != nil
}

// placeOn returns the page's media box on the printed sheet. The browser
// prints on paper at least as large as every page: a page sits at the
// sheet's top left corner, a page printed rotated to the left at its bottom
// left and one rotated to the right at its top right. A rotated page's
// width and height swap on the sheet.
func (s PageSize) placeOn(sheet rect) rect {
	w, h := s.Width, s.Height
	if s.Rotation == "rotate-left" || s.Rotation == "rotate-right" {
		w, h = h, w
	}
	left, bottom := sheet.llx, sheet.ury-h
	switch s.Rotation {
	case "rotate-left":
		bottom = sheet.lly
	case "rotate-right":
		left = sheet.urx - w
	}
	return rect{left, bottom, left + w, bottom + h}
}

// sheetOf reads the page's media box, inherited from the page tree if the
// page has none (7.7.3.4). The values are held in single precision, the
// precision the PDF is written with.
func sheetOf(doc *document, page pageLeaf) (rect, error) {
	v, ok := page.dict.vals["MediaBox"]
	for i := len(page.ancestors) - 1; !ok && i >= 0; i-- {
		node, err := doc.dict(page.ancestors[i])
		if err != nil {
			return rect{}, err
		}
		v, ok = node.vals["MediaBox"]
	}
	if !ok {
		return rect{}, fmt.Errorf("no inherited MediaBox")
	}
	v, err := doc.resolve(v)
	if err != nil {
		return rect{}, err
	}
	a, ok := v.(pdfArray)
	if !ok || len(a) != 4 {
		return rect{}, fmt.Errorf("bad MediaBox")
	}
	var c [4]float64
	for i := range c {
		f, ok := number(a[i])
		if !ok {
			return rect{}, fmt.Errorf("bad MediaBox")
		}
		c[i] = float64(float32(f))
	}
	return rect{c[0], c[1], c[2], c[3]}, nil
}

// setPageBoundaries gives every page its media, bleed and trim boxes
// (14.11.2) from the viewer's measurements, one per laid-out page, and
// reports whether any page got them. A trailing page the browser printed
// beyond the viewer's pages is dropped first. When the page counts still
// differ the boxes are left as printed.
func setPageBoundaries(doc *document, edit *update, catalog *pdfDict, sizes []PageSize) (bool, error) {
	leaves, err := pageLeaves(doc, catalog)
	if err != nil {
		return false, err
	}
	if len(leaves) == len(sizes)+1 {
		if err := dropPage(doc, edit, leaves[len(sizes)]); err != nil {
			return false, err
		}
		leaves = leaves[:len(sizes)]
	}
	if len(leaves) != len(sizes) {
		return false, nil
	}
	set := false
	for i, size := range sizes {
		if !size.usable() {
			continue
		}
		sheet, err := sheetOf(doc, leaves[i])
		if err != nil {
			return false, fmt.Errorf("page %d: %w", i+1, err)
		}
		media := size.placeOn(sheet)
		page := leaves[i].dict.clone()
		page.set("MediaBox", media.array())
		page.set("BleedBox", media.inset(*size.BleedInset).array())
		page.set("TrimBox", media.inset(*size.BleedInset+*size.Bleed).array())
		edit.put(leaves[i].ref.num, page)
		set = true
	}
	return set, nil
}
