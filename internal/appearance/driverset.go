package appearance

import (
	"fmt"
	"path"
	"path/filepath"

	"github.com/blackwell-systems/bibliomatics/internal/driver"
)

// DriverSet is a checked role set in the form the renderer driver prints it:
// the sentinel stylesheets to serve and, per appearance, its sentinel
// replacements and theme images. Build it once per edition with
// NewDriverSet; For gives the driver.Set of one render (the edition entry
// or a unit page that links the same stylesheets from the same directory).
type DriverSet struct {
	// Overlay serves each linked stylesheet (by cleaned href, relative to
	// the entry's directory) as its sentinel version; pass it as
	// driver.Options.Overlay.
	Overlay map[string][]byte
	set     driver.Set
}

// NewDriverSet prepares rs, which CheckRoles returned for docs (the same
// documents, primary first), for the driver. Theme images are read once from
// each appearance's directory and inlined as data URLs.
func NewDriverSet(rs *RoleSet, docs []*Document) (*DriverSet, error) {
	if len(docs) != len(rs.Appearances) {
		return nil, fmt.Errorf("%d documents for %d appearances", len(docs), len(rs.Appearances))
	}
	ds := &DriverSet{Overlay: map[string][]byte{}, set: driver.Set{Sentinels: rs.Sentinels()}}
	for href, text := range rs.Sheets {
		ds.Overlay[path.Clean(href)] = []byte(text)
	}
	for i, name := range rs.Appearances {
		inline := map[string]string{}
		for from, to := range rs.Images[name] {
			du, err := dataURL(filepath.Join(docs[i].Dir, filepath.FromSlash(to)))
			if err != nil {
				return nil, err
			}
			inline[from] = du
		}
		ds.set.Appearances = append(ds.set.Appearances, driver.Appearance{Name: name, Replace: rs.Replacements(i), Images: inline})
	}
	return ds, nil
}

// For returns the driver.Set for one render of html, the page the driver
// lays out: every appearance must replace exactly the theme images that
// html itself shows.
func (ds *DriverSet) For(html string) *driver.Set {
	out := &driver.Set{Sentinels: ds.set.Sentinels}
	for _, a := range ds.set.Appearances {
		a.ImageCount = themedImageCount(html, a.Images)
		out.Appearances = append(out.Appearances, a)
	}
	return out
}
