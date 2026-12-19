package units

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// stateFile records, in the units cache directory, what the last passing
// build rendered each unit from, so that the next build can explain why a
// unit renders again. It is advisory: the render cache decides what renders,
// and a missing or unreadable state only loses the explanations.
const stateFile = "units-state.json"

// buildState is the record of one passing build.
type buildState struct {
	SchemaVersion int                    `json:"schema_version"`
	Identity      string                 `json:"identity"`
	Inputs        string                 `json:"inputs_sha256"`
	Units         map[string]unitDigests `json:"units"`
	// Edition digests everything the assembled output depends on (see
	// editionKey); Output is the output's digest and Manifest the passing
	// manifest, so an unchanged edition reuses the output without rendering.
	Edition  string    `json:"edition_sha256,omitempty"`
	Output   string    `json:"output_sha256,omitempty"`
	Manifest *Manifest `json:"manifest,omitempty"`
}

// editionKey digests the inputs of the assembled output: the unit render
// identity and shared inputs, the configuration, the converted edition, the
// output path, this executable (splitting, reconciliation and assembly) and
// the qpdf it assembles with.
func editionKey(identity, inputs, config, html, output string) (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	tool, err := fileSHA(exe)
	if err != nil {
		return "", err
	}
	qpdf, err := exec.Command("qpdf", "--version").Output()
	if err != nil {
		return "", fmt.Errorf("qpdf: %w", err)
	}
	h := sha256.New()
	for _, part := range []string{identity, inputs, config, textSHA(html), output, tool, string(qpdf)} {
		fmt.Fprintf(h, "%d:%s\n", len(part), part)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// reuse returns the previous passing manifest, marked as reused, when the
// edition key, the output and every unit and folio sheet render it recorded
// are unchanged; otherwise nil.
func reuse(prior *buildState, key, output string) *Manifest {
	if prior == nil || prior.Manifest == nil || prior.Edition != key || prior.Output == "" {
		return nil
	}
	if sum, err := fileSHA(output); err != nil || sum != prior.Output {
		return nil
	}
	m := *prior.Manifest
	m.Units = append([]UnitRecord(nil), prior.Manifest.Units...)
	for i := range m.Units {
		u := &m.Units[i]
		if sum, err := fileSHA(u.PDF); err != nil || sum != u.PDFSHA256 {
			return nil
		}
		u.Status, u.Reasons, u.Seconds = "cache-hit", nil, 0
	}
	if m.FolioSheet != nil {
		sheet := *m.FolioSheet
		if sum, err := fileSHA(sheet.PDF); err != nil || sum != sheet.PDFSHA256 {
			return nil
		}
		sheet.Status, sheet.Seconds = "cache-hit", 0
		m.FolioSheet = &sheet
	}
	m.Appearances = append([]AppearanceRecord(nil), prior.Manifest.Appearances...)
	for _, a := range m.Appearances {
		if sum, err := fileSHA(a.Output); err != nil || sum != a.OutputSHA256 {
			return nil
		}
	}
	m.Reused, m.Unexplained, m.Browser, m.CachePruned = true, nil, nil, 0
	m.Seconds = map[string]float64{}
	return &m
}

// unitDigests separates a unit's own content from the page numbers it prints.
type unitDigests struct {
	Source  string `json:"source_sha256"`  // the split unit before page numbers
	Printed string `json:"printed_sha256"` // the document rendered, page numbers included
	Lead    bool   `json:"lead,omitempty"` // rendered behind a lead page, to start on a verso
}

func textSHA(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// inputsSHA digests the shared inputs every unit depends on, by path and
// content, and the optional ones (style sheet resources) by path and content
// or as absent; with no optional input the digest is the required one's.
func inputsSHA(root string, paths []string, optional ...string) (string, error) {
	sorted := append([]string{}, paths...)
	sort.Strings(sorted)
	h := sha256.New()
	for _, p := range sorted {
		sum, err := fileSHA(filepath.Join(root, filepath.FromSlash(p)))
		if err != nil {
			return "", err
		}
		fmt.Fprintf(h, "%s\x00%s\n", p, sum)
	}
	opt := append([]string{}, optional...)
	sort.Strings(opt)
	for _, p := range opt {
		sum := "absent"
		if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(p))); err == nil {
			if sum, err = fileSHA(filepath.Join(root, filepath.FromSlash(p))); err != nil {
				return "", err
			}
		} else if !os.IsNotExist(err) {
			return "", err
		}
		fmt.Fprintf(h, "optional %s\x00%s\n", p, sum)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func readState(dir string) *buildState {
	b, err := os.ReadFile(filepath.Join(dir, stateFile))
	if err != nil {
		return nil
	}
	var s buildState
	if json.Unmarshal(b, &s) != nil || s.SchemaVersion != 1 {
		return nil
	}
	return &s
}

func writeState(dir string, s *buildState) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(dir, stateFile)
	tmp := path + ".partial"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// renderReasons explains why a unit rendered instead of hitting the cache,
// against the previous passing build. An empty result means nothing in the
// previous build's record explains it (for example a cache entry removed by
// hand); the caller reports such units as unexplained.
func renderReasons(prior *buildState, current *buildState, name string) []string {
	if prior == nil {
		return []string{"no previous build"}
	}
	before, ok := prior.Units[name]
	if !ok {
		return []string{"new unit"}
	}
	now := current.Units[name]
	var reasons []string
	if prior.Identity != current.Identity {
		reasons = append(reasons, "toolchain")
	}
	if prior.Inputs != current.Inputs {
		reasons = append(reasons, "shared inputs")
	}
	switch {
	case before.Source != now.Source:
		reasons = append(reasons, "content")
	case before.Lead != now.Lead:
		reasons = append(reasons, "start parity")
	case before.Printed != now.Printed:
		reasons = append(reasons, "page numbers")
	}
	return reasons
}

// cacheEntry matches the render cache entries a units build writes, with
// their cache metadata and lock files.
var cacheEntry = regexp.MustCompile(`^(unit|probe|folios)-[0-9a-z-]+(\.set\.json|(\.[A-Za-z][A-Za-z0-9_-]*)*\.pdf)(\.cache\.json|\.cache\.lock|\.pages\.json|\.facts\.json|\.graph\.json|\.sha256)?$`)

// pruneCache removes the unit, probe and folio renders in dir (with their
// cache metadata and lock files) that the build did not use, so the cache
// holds one build's renders, intermediate rounds included. It returns the
// number of renders removed.
func pruneCache(dir string, used map[string]bool) (int, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, err
	}
	removed := 0
	for _, e := range entries {
		name := e.Name()
		if !e.Type().IsRegular() || !cacheEntry.MatchString(name) {
			continue
		}
		base := name
		for _, suffix := range []string{".cache.json", ".cache.lock", ".sha256"} {
			base = strings.TrimSuffix(base, suffix)
		}
		if used[base] {
			continue
		}
		if err := os.Remove(filepath.Join(dir, name)); err != nil {
			return removed, err
		}
		if base == name {
			removed++
		}
	}
	return removed, nil
}
