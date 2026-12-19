package units

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/blackwell-systems/bibliomatics/internal/appearance"
	"github.com/blackwell-systems/bibliomatics/internal/workspace"
)

// An unchanged edition is reused before the unit contract check and the
// split (earlyReuse): the edition key is a function of the configuration,
// the converted edition and its linked style sheets and local sources, the
// toolchain, this executable and, with appearances, the role contract's
// appearance set, none of which needs the check or the split. When the key
// cannot be computed early, or anything does not match, the full path runs
// and decides again from the same inputs.

// editionSource is the converted edition as loaded from the book checkout.
type editionSource struct {
	root  workspace.Root
	entry string
	doc   *appearance.Document
}

func loadEditionSource(c *Config) (*editionSource, error) {
	root, err := workspace.Open(c.base)
	if err != nil {
		return nil, err
	}
	entry := c.Path(c.Entry)
	doc, err := appearance.Load(entry)
	if err != nil {
		return nil, err
	}
	return &editionSource{root: root, entry: entry, doc: doc}, nil
}

// keyInputs is everything the edition key digests but the edition text:
// the shared inputs every unit depends on, the toolchain and the unit
// render identity.
type keyInputs struct {
	common                []string // book-relative shared inputs, sorted
	sheetRes              *sheetResources
	viewerSHA, browserSHA string
	aset                  *appearanceSet
	identity              string
}

// rolesError is a role contract refusal; units render records it as the
// roles gate.
type rolesError struct{ err error }

func (e rolesError) Error() string { return e.err.Error() }
func (e rolesError) Unwrap() error { return e.err }

func readKeyInputs(c *Config, rc *RenderConfig, src *editionSource) (*keyInputs, error) {
	doc, root := src.doc, src.root
	// Inputs every unit depends on besides its own HTML.
	common := []string{}
	for _, s := range doc.Sheets {
		rel, err := root.Relative(s.Path)
		if err != nil {
			return nil, err
		}
		common = append(common, rel)
	}
	// Local sources of real start tags, read with the appearances contract's
	// HTML scanner (escaped markup in listings and raw text load nothing),
	// resolved like style sheet references; those not followed are recorded.
	entryRel, err := root.Relative(src.entry)
	if err != nil {
		return nil, err
	}
	assets, htmlUnresolved := map[string]bool{}, []string{}
	for _, s := range appearance.SrcValues(doc.HTML) {
		_, rel, follow, record := localReference(root, src.entry, s)
		if record {
			htmlUnresolved = append(htmlUnresolved, entryRel+": "+s)
		}
		if follow {
			assets[rel] = true
		}
	}
	for a := range assets {
		common = append(common, a)
	}
	sort.Strings(common)
	var sheetPaths []string
	for _, s := range doc.Sheets {
		sheetPaths = append(sheetPaths, s.Path)
	}
	res, err := readSheetResources(root, sheetPaths, common)
	if err != nil {
		return nil, fmt.Errorf("style sheet resources: %w", err)
	}
	if len(htmlUnresolved) > 0 {
		seen := map[string]bool{}
		for _, u := range append(res.unresolved, htmlUnresolved...) {
			seen[u] = true
		}
		res.unresolved = res.unresolved[:0]
		for u := range seen {
			res.unresolved = append(res.unresolved, u)
		}
		sort.Strings(res.unresolved)
	}
	k := &keyInputs{common: common, sheetRes: res}
	if k.viewerSHA, err = fileSHA(filepath.Join(rc.ViewerLib, "js", "vivliostyle-viewer.js")); err != nil {
		return nil, fmt.Errorf("viewer: %w", err)
	}
	if k.browserSHA, err = fileSHA(rc.Browser); err != nil {
		return nil, fmt.Errorf("browser: %w", err)
	}
	k.identity = fmt.Sprintf("units/2 driver=D0 viewer=%s browser=%s", k.viewerSHA, k.browserSHA)
	if len(res.unresolved) > 0 {
		// References no input follows still key every render.
		k.identity += fmt.Sprintf(" unresolved=%q", res.unresolved)
	}
	// With appearances, the role contract runs once on the whole editions,
	// and its appearance set is part of every render's identity.
	if c.Appearances != nil {
		if k.aset, err = loadAppearances(c); err != nil {
			return nil, rolesError{err}
		}
		k.identity += " appearances=" + k.aset.digest
	}
	return k, nil
}

// editionKeyFor is the edition key and the primary output it covers.
type editionKeyFor struct {
	inputs, output, key string
}

func computeEditionKey(c *Config, rc *RenderConfig, src *editionSource, k *keyInputs) (*editionKeyFor, error) {
	inputs, err := inputsSHA(string(src.root), k.common, k.sheetRes.optional...)
	if err != nil {
		return nil, err
	}
	output, keyOutputs := c.Path(rc.Output), c.Path(rc.Output)
	if k.aset != nil {
		output, keyOutputs = k.aset.outputs[0], strings.Join(k.aset.outputs, "\n")
	}
	key, err := editionKey(k.identity, inputs, c.digest, src.doc.HTML, keyOutputs)
	if err != nil {
		return nil, err
	}
	return &editionKeyFor{inputs: inputs, output: output, key: key}, nil
}

// earlyEdition is what the early reuse decision read, kept for the full
// path when it does not reuse; a nil field was not read (or failed) and is
// read again by the full path at its usual place, with its usual errors.
type earlyEdition struct {
	src *editionSource
	key *keyInputs
	ek  *editionKeyFor
}

// earlyReuse reads the edition key's inputs and, when the previous passing
// build recorded the same key and its output and every unit and folio sheet
// render are intact, returns its manifest marked as reused (see reuse). Any
// error or mismatch returns a nil manifest: the full path decides.
func earlyReuse(c *Config, rc *RenderConfig) (*Manifest, *earlyEdition) {
	e := &earlyEdition{}
	var err error
	if e.src, err = loadEditionSource(c); err != nil {
		return nil, &earlyEdition{}
	}
	if e.key, err = readKeyInputs(c, rc, e.src); err != nil {
		// A role contract refusal included: the full path records it after
		// the unit contract check.
		return nil, &earlyEdition{src: e.src}
	}
	if e.ek, err = computeEditionKey(c, rc, e.src, e.key); err != nil {
		return nil, &earlyEdition{src: e.src, key: e.key}
	}
	return reuse(readState(c.Path(rc.Cache)), e.ek.key, e.ek.output), e
}
