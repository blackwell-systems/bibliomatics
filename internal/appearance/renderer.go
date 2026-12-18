package appearance

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

//go:embed assets/hook.mjs assets/loader.mjs
var assets embed.FS

// Renderer is one supported Vivliostyle CLI release: the build chunk the
// loader rewrites, identified by name and digest. Adding a release means
// re-deriving the rewrite anchors, re-running the equivalence suite on it
// and adding one entry.
type Renderer struct {
	CLI    string `json:"cli"`
	Core   string `json:"core"`
	Chunk  string `json:"chunk"`
	SHA256 string `json:"chunk_sha256"`
}

// Supported lists the renderers whose output geometry reuse is verified for.
var Supported = []Renderer{
	{CLI: "11.6.1", Core: "2.47.2", Chunk: "build-DWlNHY1h.js",
		SHA256: "a4f86995784c3e0ff0262ab7cbe493d7f3a80a20eea27a094e09b47f935034bb"},
}

// Installation is a resolved renderer installation (a node_modules directory).
type Installation struct {
	Renderer
	Dir   string `json:"dir"`
	Entry string `json:"entry"`
}

func packageVersion(dir, name string) (string, error) {
	b, err := os.ReadFile(filepath.Join(dir, "@vivliostyle", name, "package.json"))
	if err != nil {
		return "", err
	}
	var p struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(b, &p); err != nil {
		return "", err
	}
	return p.Version, nil
}

func fileSHA256(name string) (string, error) {
	b, err := os.ReadFile(name)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}

// Resolve identifies the renderer installed in dir. An unsupported version
// or a build chunk with another digest is a *Refusal.
func Resolve(dir string) (Installation, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return Installation{}, err
	}
	cli, err := packageVersion(abs, "cli")
	if err != nil {
		return Installation{}, refuse("no Vivliostyle CLI in %s: %v", dir, err)
	}
	core, err := packageVersion(abs, "core")
	if err != nil {
		return Installation{}, refuse("no Vivliostyle Core in %s: %v", dir, err)
	}
	for _, r := range Supported {
		if r.CLI != cli {
			continue
		}
		if r.Core != core {
			return Installation{}, refuse("Vivliostyle CLI %s with Core %s is not supported (expected Core %s)", cli, core, r.Core)
		}
		chunk := filepath.Join(abs, "@vivliostyle", "cli", "dist", r.Chunk)
		sum, err := fileSHA256(chunk)
		if err != nil {
			return Installation{}, refuse("Vivliostyle CLI %s build chunk: %v", cli, err)
		}
		if sum != r.SHA256 {
			return Installation{}, refuse("Vivliostyle CLI %s build chunk digest %s is not the supported %s", cli, sum, r.SHA256)
		}
		return Installation{Renderer: r, Dir: abs, Entry: filepath.Join(abs, "@vivliostyle", "cli", "dist", "cli.js")}, nil
	}
	return Installation{}, refuse("Vivliostyle CLI %s is not a supported renderer for geometry reuse", cli)
}

// AssetDigests identifies the embedded hook and loader.
func AssetDigests() map[string]string {
	out := map[string]string{}
	for _, name := range []string{"hook.mjs", "loader.mjs"} {
		b, err := fs.ReadFile(assets, "assets/"+name)
		if err != nil {
			panic("embedded appearance asset missing: " + err.Error())
		}
		sum := sha256.Sum256(b)
		out[name] = hex.EncodeToString(sum[:])
	}
	return out
}

// extractAssets writes the hook and loader into a new private directory.
func extractAssets() (string, error) {
	dir, err := os.MkdirTemp("", "bibliomatics-appearances-")
	if err != nil {
		return "", err
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		os.RemoveAll(dir)
		return "", err
	}
	for _, name := range []string{"hook.mjs", "loader.mjs"} {
		b, err := fs.ReadFile(assets, "assets/"+name)
		if err != nil {
			os.RemoveAll(dir)
			return "", err
		}
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o600); err != nil {
			os.RemoveAll(dir)
			return "", fmt.Errorf("extract %s: %w", name, err)
		}
	}
	return dir, nil
}
