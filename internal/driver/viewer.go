package driver

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Viewer is one supported Vivliostyle viewer build and the browser its
// equivalence with the CLI was proved on. Adding a version means re-running
// the driver equivalence suite against the CLI on it and adding one entry.
type Viewer struct {
	Viewer       string `json:"viewer"`
	Core         string `json:"core"`
	IndexSHA256  string `json:"index_sha256"`
	BundleSHA256 string `json:"bundle_sha256"`
	Browser      string `json:"browser"`
	// Reference is the CLI release whose output the driver reproduces.
	Reference string `json:"reference_cli"`
}

// SupportedViewers lists the viewer builds the driver may drive, one entry
// per browser the viewer's equivalence with the reference CLI was proved on.
// Chrome for Testing 159.0.8154.112 was proved with the CLI 11.6.1 reference
// on the same browser at 29, 109 and 515 pages (driver spike runs
// 50257702190, 50257706835 and 50257711233): same browser command line,
// edition, logical, raster and semantic equivalence with only dates and
// structure node IDs masked.
var SupportedViewers = []Viewer{{
	Viewer: "2.47.2", Core: "2.47.2",
	IndexSHA256:  "b4f77936acfef67c6d87632e28d66bdc7b06eb4fa212c487bc339e541721ba3a",
	BundleSHA256: "d5dff75fb36b95c4d645ff3d3419d0d842e324be2987c65f5a9b302a15945df8",
	Browser:      "Chrome/152.0.7977.75", Reference: "11.6.1",
}, {
	Viewer: "2.47.2", Core: "2.47.2",
	IndexSHA256:  "b4f77936acfef67c6d87632e28d66bdc7b06eb4fa212c487bc339e541721ba3a",
	BundleSHA256: "d5dff75fb36b95c4d645ff3d3419d0d842e324be2987c65f5a9b302a15945df8",
	Browser:      "Chrome/159.0.8154.112", Reference: "11.6.1",
}}

// sameBuild reports whether two entries name the same viewer build.
func sameBuild(a, b Viewer) bool {
	return a.Viewer == b.Viewer && a.Core == b.Core && a.IndexSHA256 == b.IndexSHA256 && a.BundleSHA256 == b.BundleSHA256
}

// Supports reports whether v is a supported entry for the installed viewer
// build (any of its proved browsers).
func (i Installation) Supports(v Viewer) bool {
	if !sameBuild(i.Viewer, v) {
		return false
	}
	for _, s := range SupportedViewers {
		if s == v {
			return true
		}
	}
	return false
}

// Refusal explains why the driver cannot be used; callers fall back to the CLI.
type Refusal struct{ Reason string }

func (r *Refusal) Error() string { return r.Reason }

// Installation is a resolved viewer installation.
type Installation struct {
	Viewer
	Lib string `json:"lib"`
}

func fileDigest(name string) (string, error) {
	b, err := os.ReadFile(name)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}

// ResolveViewer identifies the viewer installed under a node_modules
// directory. An unknown version or a file with another digest is a *Refusal.
func ResolveViewer(nodeModules string) (Installation, error) {
	read := func(name string) (string, error) {
		b, err := os.ReadFile(filepath.Join(nodeModules, "@vivliostyle", name, "package.json"))
		if err != nil {
			return "", err
		}
		var p struct {
			Version string `json:"version"`
		}
		err = json.Unmarshal(b, &p)
		return p.Version, err
	}
	viewer, err := read("viewer")
	if err != nil {
		return Installation{}, &Refusal{Reason: fmt.Sprintf("no Vivliostyle viewer in %s: %v", nodeModules, err)}
	}
	core, err := read("core")
	if err != nil {
		return Installation{}, &Refusal{Reason: fmt.Sprintf("no Vivliostyle core in %s: %v", nodeModules, err)}
	}
	lib := filepath.Join(nodeModules, "@vivliostyle", "viewer", "lib")
	for _, v := range SupportedViewers {
		if v.Viewer != viewer || v.Core != core {
			continue
		}
		index, err := fileDigest(filepath.Join(lib, "index.html"))
		if err != nil || index != v.IndexSHA256 {
			return Installation{}, &Refusal{Reason: fmt.Sprintf("viewer %s index.html digest %s is not the supported %s", viewer, index, v.IndexSHA256)}
		}
		bundle, err := fileDigest(filepath.Join(lib, "js", "vivliostyle-viewer.js"))
		if err != nil || bundle != v.BundleSHA256 {
			return Installation{}, &Refusal{Reason: fmt.Sprintf("viewer %s bundle digest %s is not the supported %s", viewer, bundle, v.BundleSHA256)}
		}
		abs, err := filepath.Abs(lib)
		if err != nil {
			return Installation{}, err
		}
		return Installation{Viewer: v, Lib: abs}, nil
	}
	return Installation{}, &Refusal{Reason: fmt.Sprintf("Vivliostyle viewer %s with core %s is not supported by the renderer driver", viewer, core)}
}

// ForBrowser returns the installation's entry for the running browser: the
// supported entry of the same viewer build that names the browser's version.
// Any other browser is a *Refusal.
func (i Installation) ForBrowser(b *Browser) (Installation, error) {
	v, err := b.Version()
	if err != nil {
		return Installation{}, err
	}
	var names []string
	for _, s := range SupportedViewers {
		if !sameBuild(i.Viewer, s) {
			continue
		}
		if s.Browser == v {
			return Installation{Viewer: s, Lib: i.Lib}, nil
		}
		names = append(names, s.Browser)
	}
	return Installation{}, &Refusal{Reason: fmt.Sprintf("browser %s is not supported with viewer %s (supported: %s)",
		v, i.Viewer.Viewer, strings.Join(names, ", "))}
}

// CheckBrowser refuses a browser the installed viewer build was not proved on.
func (i Installation) CheckBrowser(b *Browser) error {
	_, err := i.ForBrowser(b)
	return err
}
