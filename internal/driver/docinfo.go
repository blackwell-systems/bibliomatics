package driver

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Property IRIs of the viewer's publication metadata.
const (
	dublinCore  = "http://purl.org/dc/terms/"
	packageMeta = "http://idpf.org/epub/vocab/package/meta/#"
)

// viewerMetadata is coreViewer.getMetadata(): for each property IRI, the
// entries found for it, each with its value in "v". The viewer documents
// the first entry as the primary one.
type viewerMetadata map[string][]struct {
	V string `json:"v"`
}

// values returns the property's entry values and whether the property is
// present at all.
func (m viewerMetadata) values(property string) ([]string, bool) {
	entries, present := m[property]
	out := make([]string, len(entries))
	for i, e := range entries {
		out[i] = e.V
	}
	return out, present
}

// primary is the property's first value, or "".
func (m viewerMetadata) primary(property string) string {
	if v, _ := m.values(property); len(v) > 0 {
		return v[0]
	}
	return ""
}

// infoFields map document information entries (ISO 32000-1 14.3.3, Table
// 317) to metadata properties, in the order the entries are written. With
// join set, every value of the property is joined with it; otherwise only the
// primary value is used. An entry with an empty value is left out, except
// with always, which writes it whenever the property is present.
var infoFields = []struct {
	key, property, join string
	always              bool
}{
	{key: "Title", property: dublinCore + "title"},
	{key: "Author", property: dublinCore + "creator", join: "; "},
	{key: "Subject", property: dublinCore + "description"},
	{key: "Keywords", property: dublinCore + "subject", join: " ", always: true},
}

// infoEntry is one document information entry to write as a text string.
type infoEntry struct{ key, value string }

// publicationInfo derives the document information entries and the
// publication's language from the viewer's metadata and versions.
func publicationInfo(r *Result) ([]infoEntry, string, error) {
	var m viewerMetadata
	if len(r.Metadata) > 0 && string(r.Metadata) != "null" {
		if err := json.Unmarshal(r.Metadata, &m); err != nil {
			return nil, "", fmt.Errorf("metadata: %w", err)
		}
	}
	var entries []infoEntry
	for _, f := range infoFields {
		values, present := m.values(f.property)
		value := ""
		switch {
		case f.join != "":
			value = strings.Join(values, f.join)
		case len(values) > 0:
			value = values[0]
		}
		if value != "" || (f.always && present) {
			entries = append(entries, infoEntry{f.key, value})
		}
	}
	entries = append(entries, infoEntry{"Creator", producedBy(r.CoreVersion, r.BrowserVersion)})
	created := m.primary(packageMeta + "created")
	if created == "" {
		created = m.primary(packageMeta + "date")
	}
	if date := pdfDate(created); date != "" {
		entries = append(entries, infoEntry{"CreationDate", date})
	}
	return entries, m.primary(dublinCore + "language"), nil
}

// producedBy names the layout engine and browser for the /Creator entry.
func producedBy(core, browser string) string {
	engine := "Vivliostyle.js " + core
	if browser != "" {
		engine += "; " + browser
	}
	return "Vivliostyle (" + engine + ")"
}

// pdfDate converts an RFC 3339 date-time or a calendar date (YYYY-MM-DD)
// to a PDF date in UTC (ISO 32000-1 7.9.4), or returns "" for anything else.
func pdfDate(s string) string {
	for _, layout := range []string{time.RFC3339, time.DateOnly} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC().Format("D:20060102150405Z")
		}
	}
	return ""
}

// writeDocumentInfo writes the entries into the document information
// dictionary, keeping the browser's own entries (such as /Producer and
// /ModDate) and creating the dictionary when the trailer has none.
func writeDocumentInfo(doc *document, edit *update, entries []infoEntry) error {
	info := newDict()
	ref, existing := doc.trailer.vals["Info"].(pdfRef)
	if existing {
		old, err := doc.dict(ref)
		if err != nil {
			return err
		}
		info = old.clone()
	}
	for _, e := range entries {
		info.set(e.key, textString(e.value))
	}
	if existing {
		edit.put(ref.num, info)
	} else {
		doc.trailer.set("Info", edit.add(info))
	}
	return nil
}
