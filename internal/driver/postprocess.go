package driver

import (
	"encoding/json"
	"fmt"
)

// PDF versions, as ten times the version number (14 for PDF 1.4), that the
// entries PostProcess writes need, from the "PDF 1.x" notes of ISO 32000-1.
const (
	versionFloor      = 12 // never declared lower than PDF 1.2
	versionBoundaries = 13 // BleedBox and TrimBox (Table 30)
	versionDirection  = 13 // ViewerPreferences /Direction (Table 150)
	versionLang       = 14 // catalog /Lang (Table 28)
)

// PostProcess turns the PDF the browser printed into the publication's PDF,
// using what the viewer reported about the layout in r:
//
//   - page boundaries (ISO 32000-1 14.11.2): every page gets a MediaBox,
//     BleedBox and TrimBox from its measured size; when the browser printed
//     exactly one page more than the viewer laid out, that trailing page is
//     first taken out of the page tree (7.7.3.2);
//   - the document information dictionary (14.3.3) from the publication
//     metadata;
//   - catalog entries (7.7.2): /Lang, /ViewerPreferences with /Direction
//     /R2L for a right-to-left page progression, /Outlines (12.3.3) from the
//     table of contents, and /Version when an entry needs a later version
//     than the file header declares (7.5.2).
//
// The result is a complete new file with a single cross-reference table,
// every real number in single precision and all stream data unchanged.
func PostProcess(printed []byte, r *Result) ([]byte, error) {
	info, language, err := publicationInfo(r)
	if err != nil {
		return nil, err
	}
	contents, err := tableOfContents(r.TOC)
	if err != nil {
		return nil, err
	}
	doc, err := parseDocument(printed)
	if err != nil {
		return nil, err
	}
	edit, err := doc.newUpdate()
	if err != nil {
		return nil, err
	}
	catalogRef, ok := doc.trailer.vals["Root"].(pdfRef)
	if !ok {
		return nil, fmt.Errorf("trailer has no /Root reference")
	}
	catalog, err := doc.dict(catalogRef)
	if err != nil {
		return nil, err
	}

	needed := versionFloor
	need := func(v int) { needed = max(needed, v) }
	bounded, err := setPageBoundaries(doc, edit, catalog, r.PageSizes)
	if err != nil {
		return nil, err
	}
	if bounded {
		need(versionBoundaries)
	}
	if err := writeDocumentInfo(doc, edit, info); err != nil {
		return nil, err
	}

	// The catalog keeps its entries; new ones follow in a fixed order.
	updated := catalog.clone()
	if language != "" {
		updated.set("Lang", textString(language))
		need(versionLang)
	}
	if r.Progression == "rtl" {
		prefs := newDict()
		if existing, ok := updated.vals["ViewerPreferences"]; ok {
			if d, err := doc.dict(existing); err == nil {
				prefs = d.clone()
			}
		}
		prefs.set("Direction", pdfName("R2L"))
		updated.set("ViewerPreferences", prefs)
		need(versionDirection)
	}
	if len(contents) > 0 {
		updated.set("Outlines", writeOutline(edit, contents))
	}
	if needed > doc.version {
		updated.set("Version", pdfName(fmt.Sprintf("%d.%d", needed/10, needed%10)))
	}
	edit.put(catalogRef.num, updated)
	return edit.rewrite()
}

// tableOfContents decodes the viewer's table of contents; null or absent
// means none.
func tableOfContents(raw json.RawMessage) ([]tocEntry, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var entries []tocEntry
	if err := json.Unmarshal(raw, &entries); err != nil {
		return nil, fmt.Errorf("table of contents: %w", err)
	}
	return entries, nil
}

// clone returns a shallow copy that keeps the key order.
func (d *pdfDict) clone() *pdfDict {
	c := &pdfDict{keys: append([]string(nil), d.keys...), vals: make(map[string]any, len(d.vals))}
	for k, v := range d.vals {
		c.vals[k] = v
	}
	return c
}
