package units

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"slices"
)

// PageSet is the targeted page selection of a units build against a
// previous build (#54 item 6): every output page whose raster can differ.
// It is for development only; a targeted verification never stands in for
// a full one.
type PageSet struct {
	SchemaVersion int    `json:"schema_version"`
	Scope         string `json:"scope"`
	// Appearance is the appearance compared ("" for the primary output).
	Appearance string `json:"appearance,omitempty"`
	// Pages are the targeted output pages (1-based, ascending).
	Pages []int `json:"pages"`
	// Ranges group consecutive targeted pages with one reason.
	Ranges                 []PageRange `json:"ranges"`
	TotalPages             int         `json:"total_pages"`
	PreviousTotalPages     int         `json:"previous_total_pages,omitempty"`
	ManifestSHA256         string      `json:"manifest_sha256"`
	PreviousManifestSHA256 string      `json:"previous_manifest_sha256,omitempty"`
}

// PageRange is a run of targeted pages with the reason they are targeted.
type PageRange struct {
	First  int    `json:"first"`
	Last   int    `json:"last"`
	Reason string `json:"reason"`
}

// Reasons a page is targeted.
const (
	ReasonNoPrevious = "no previous build"
	ReasonFolioSheet = "folio sheet changed"
	ReasonBeyond     = "beyond the previous build"
	ReasonUnitPrint  = "unit print changed"
	ReasonMoved      = "different unit page"
	ReasonFolioStamp = "folio shown or suppressed differently"
	ReasonUncovered  = "no unit holds the page"
)

// pageIdentity is what determines an output page's raster in a units
// build: the unit page printed there (its unit's print and its index among
// the unit's kept pages) and whether the folio sheet's page is stamped on
// it. The folio sheet itself is compared once for the whole build.
type pageIdentity struct {
	unit    string // unit name, for the reason only
	print   string // SHA-256 of the unit's print ("" for a page no unit holds)
	index   int    // 1-based among the unit's kept pages
	stamped bool
}

// folioSheet identifies a build's folio sheet: the joined sheet's SHA-256
// and, when recorded, each chunk's SHA-256 and the pages per chunk.
type folioSheet struct {
	sha        string
	chunks     []string
	chunkPages int
}

// page is the identity of the sheet page n (0-based): its chunk's SHA-256,
// or "" beyond the recorded chunks.
func (f folioSheet) page(n int) string {
	if k := n / f.chunkPages; k < len(f.chunks) {
		return f.chunks[k]
	}
	return ""
}

// chunked reports whether two sheets can be compared chunk by chunk: both
// record chunks of the same size. Otherwise only the whole sheets compare.
func chunked(a, b folioSheet) bool {
	return a.chunkPages > 0 && a.chunkPages == b.chunkPages && len(a.chunks) > 0 && len(b.chunks) > 0
}

// pageIdentities maps every output page of a build to its identity, with
// its folio sheet, for the primary output or an appearance.
func pageIdentities(m *Manifest, appearance string) ([]pageIdentity, folioSheet, error) {
	total, sheet := m.Pages, folioSheet{}
	if m.FolioSheet != nil {
		sheet = folioSheet{sha: m.FolioSheet.PDFSHA256, chunks: m.FolioSheet.Chunks, chunkPages: m.FolioSheet.ChunkPages}
	}
	if appearance != "" {
		found := false
		for _, a := range m.Appearances {
			if a.Name == appearance {
				total, found = a.Pages, true
				sheet = folioSheet{sha: a.FolioSheetSHA256, chunks: a.FolioSheetChunks, chunkPages: a.FolioChunkPages}
			}
		}
		if !found {
			return nil, sheet, fmt.Errorf("the manifest has no appearance %q", appearance)
		}
	}
	if total < 1 || sheet.sha == "" {
		return nil, sheet, fmt.Errorf("the manifest records no output pages or folio sheet")
	}
	out := make([]pageIdentity, total)
	covered := make([]bool, total)
	for _, u := range m.Units {
		print := u.PDFSHA256
		if appearance != "" {
			print = u.Prints[appearance]
			if print == "" {
				return nil, sheet, fmt.Errorf("unit %s records no print of appearance %q", u.Name, appearance)
			}
		}
		if u.Start < 1 || u.Pages < 0 || u.Start+u.Pages-1 > total {
			return nil, sheet, fmt.Errorf("unit %s pages %d+%d lie outside the output's %d pages", u.Name, u.Start, u.Pages, total)
		}
		for i := 1; i <= u.Pages; i++ {
			n := u.Start + i - 2
			if covered[n] {
				return nil, sheet, fmt.Errorf("output page %d is held by two units", n+1)
			}
			covered[n] = true
			out[n] = pageIdentity{unit: u.Name, print: print, index: i, stamped: !slices.Contains(u.Unnumbered, i)}
		}
	}
	return out, sheet, nil
}

// TargetedPages is the targeted page set of build cur against build prev
// (nil: every page). A page is targeted when its identity differs, when
// it lies beyond prev's pages, or when its folio sheet page may differ: if
// both builds record sheet chunks of the same size, when the chunk holding
// the page differs (or exists in one build only) and the page shows a
// folio in either build; otherwise, when the whole sheets differ (a change
// of chunk size targets every page).
// Assembly-only changes (destinations, outline, links, structure) are not
// painted and are left to the full checks.
func TargetedPages(cur, prev *Manifest, appearance string) (PageSet, error) {
	s := PageSet{SchemaVersion: 1, Scope: "targeted", Appearance: appearance, Pages: []int{}, Ranges: []PageRange{}}
	now, sheet, err := pageIdentities(cur, appearance)
	if err != nil {
		return s, fmt.Errorf("manifest: %w", err)
	}
	s.TotalPages = len(now)
	reasons := make([]string, len(now))
	switch {
	case prev == nil:
		for i := range reasons {
			reasons[i] = ReasonNoPrevious
		}
	default:
		if !prev.Passed {
			return s, fmt.Errorf("the previous build did not pass; target against a passing build")
		}
		before, oldSheet, err := pageIdentities(prev, appearance)
		if err != nil {
			return s, fmt.Errorf("previous manifest: %w", err)
		}
		s.PreviousTotalPages = len(before)
		for i, id := range now {
			switch {
			case sheet.sha != oldSheet.sha && !chunked(sheet, oldSheet):
				reasons[i] = ReasonFolioSheet
			case sheet.sha != oldSheet.sha && i < len(before) && (id.stamped || before[i].stamped) &&
				sheet.page(i) != oldSheet.page(i):
				reasons[i] = ReasonFolioSheet
			case i >= len(before):
				reasons[i] = ReasonBeyond
			case id.print == "" || before[i].print == "":
				// Units leave no gaps (a recto break's blank verso is a kept
				// page of the unit before); a page no unit holds is checked.
				reasons[i] = ReasonUncovered
			case id == before[i]:
			case id.unit == before[i].unit && id.index == before[i].index && id.print != before[i].print:
				reasons[i] = ReasonUnitPrint
			case id.print != before[i].print || id.index != before[i].index:
				reasons[i] = ReasonMoved
			default:
				reasons[i] = ReasonFolioStamp
			}
		}
	}
	for i, r := range reasons {
		if r == "" {
			continue
		}
		p := i + 1
		s.Pages = append(s.Pages, p)
		if k := len(s.Ranges) - 1; k >= 0 && s.Ranges[k].Last == p-1 && s.Ranges[k].Reason == r {
			s.Ranges[k].Last = p
		} else {
			s.Ranges = append(s.Ranges, PageRange{First: p, Last: p, Reason: r})
		}
	}
	return s, nil
}

// ReadManifest reads a units render manifest and its SHA-256.
func ReadManifest(name string) (*Manifest, string, error) {
	b, err := os.ReadFile(name)
	if err != nil {
		return nil, "", err
	}
	var m Manifest
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, "", fmt.Errorf("%s: %w", name, err)
	}
	sum := sha256.Sum256(b)
	return &m, hex.EncodeToString(sum[:]), nil
}
