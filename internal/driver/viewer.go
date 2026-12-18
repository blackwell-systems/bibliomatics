package driver

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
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

// SupportedViewers lists the viewer builds the driver may drive.
var SupportedViewers = []Viewer{{
	Viewer: "2.47.2", Core: "2.47.2",
	IndexSHA256:  "b4f77936acfef67c6d87632e28d66bdc7b06eb4fa212c487bc339e541721ba3a",
	BundleSHA256: "d5dff75fb36b95c4d645ff3d3419d0d842e324be2987c65f5a9b302a15945df8",
	Browser:      "Chrome/152.0.7977.75", Reference: "11.6.1",
}}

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

// CheckBrowser refuses a browser other than the one the viewer entry names.
func (i Installation) CheckBrowser(b *Browser) error {
	v, err := b.Version()
	if err != nil {
		return err
	}
	if v != i.Browser {
		return &Refusal{Reason: fmt.Sprintf("browser %s is not the supported %s", v, i.Browser)}
	}
	return nil
}
