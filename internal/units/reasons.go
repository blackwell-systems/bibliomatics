package units

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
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
}

// unitDigests separates a unit's own content from the page numbers it prints.
type unitDigests struct {
	Source  string `json:"source_sha256"`  // the split unit before page numbers
	Printed string `json:"printed_sha256"` // the document rendered, page numbers included
}

func textSHA(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// inputsSHA digests the shared inputs every unit depends on, by path and content.
func inputsSHA(root string, paths []string) (string, error) {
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
	if before.Source != now.Source {
		reasons = append(reasons, "content")
	} else if before.Printed != now.Printed {
		reasons = append(reasons, "page numbers")
	}
	return reasons
}

// cacheEntry matches the render cache entries a units build writes, with
// their cache metadata and lock files.
var cacheEntry = regexp.MustCompile(`^(unit|probe|folios)-[0-9a-z-]+\.pdf(\.cache\.json|\.cache\.lock)?$`)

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
		base := strings.TrimSuffix(strings.TrimSuffix(name, ".cache.json"), ".cache.lock")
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
