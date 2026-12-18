package appearance

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/blackwell-systems/bibliomatics/internal/driver"
)

// VerifyReport is the output of appearances verify.
type VerifyReport struct {
	SchemaVersion  int      `json:"schema_version"`
	Manifest       string   `json:"manifest"`
	ManifestSHA256 string   `json:"manifest_sha256"`
	Appearances    int      `json:"appearances"`
	Findings       []string `json:"findings"`
	Passed         bool     `json:"passed"`
}

// Verify re-checks a render manifest against the current configuration,
// renderer, embedded assets and output files, failing closed: every listed
// output must exist with its recorded digest and size, every gate must have
// passed (or be a recorded not-run that the configuration allows), and the
// manifest must describe this configuration, renderer and hook. With
// release set a draft manifest is refused.
func Verify(c *Config, manifestPath string, release bool) (*VerifyReport, error) {
	b, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil, err
	}
	r := &VerifyReport{SchemaVersion: 1, Manifest: manifestPath, Findings: []string{}}
	r.ManifestSHA256, _, _ = digestFile(manifestPath)
	add := func(format string, args ...any) { r.Findings = append(r.Findings, fmt.Sprintf(format, args...)) }
	var m Manifest
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		add("manifest is not a valid appearances manifest: %v", err)
		return r, nil
	}
	if m.SchemaVersion != 1 {
		add("unsupported manifest schema_version %d", m.SchemaVersion)
	}
	if !m.Passed || len(m.Failures) > 0 {
		add("the render did not pass: %s", strings.Join(m.Failures, "; "))
	}
	if m.ConfigSHA256 != c.digest {
		add("the manifest was written for another configuration (config_sha256 %s, current %s)", m.ConfigSHA256, c.digest)
	}
	if m.Mode != c.Mode || m.Lanes != c.Lanes || m.Port != c.Port || m.Derive != c.Derive {
		add("mode, lanes or port differ from the configuration")
	}
	switch m.Engine {
	case EngineCLI:
	case EngineDriver:
		if c.Renderer.Driver != EngineDriver {
			add("the manifest was rendered by the renderer driver, the configuration selects %s", c.Renderer.Driver)
		}
		inst, err := driver.ResolveViewer(c.Path(c.Renderer.Dir))
		var refusal *driver.Refusal
		switch {
		case errors.As(err, &refusal):
			add("the renderer driver's viewer is no longer supported here: %s", refusal.Reason)
		case err != nil:
			return nil, err
		case m.Driver == nil || !inst.Supports(m.Driver.Viewer):
			add("the manifest was written with another viewer")
		}
	default:
		add("unknown engine %q", m.Engine)
	}
	if release && m.Mode == ModeDraftUntagged {
		add("draft-untagged output is refused by the release profile")
	}
	current := AssetDigests()
	for name, sum := range current {
		if m.Assets[name] != sum {
			add("the manifest was written with another %s (%s, current %s)", name, m.Assets[name], sum)
		}
	}
	derivedAny := false
	for _, a := range m.Appearances {
		if a.Method == "derived" || a.Method == "primary" {
			derivedAny = true
		}
	}
	if derivedAny && m.Engine == EngineCLI {
		inst, err := Resolve(c.Path(c.Renderer.Dir))
		var refusal *Refusal
		switch {
		case errors.As(err, &refusal):
			add("derived outputs were printed by a renderer that is no longer supported here: %s", refusal.Reason)
		case err != nil:
			return nil, err
		case m.Renderer == nil || m.Renderer.Renderer != inst.Renderer:
			add("the manifest was written with another renderer")
		}
	}
	byName := map[string]Result{}
	for _, a := range m.Appearances {
		if _, dup := byName[a.Name]; dup {
			add("appearance %s is listed twice", a.Name)
		}
		byName[a.Name] = a
	}
	if len(byName) != len(c.Appearances) {
		add("the manifest lists %d appearances, the configuration %d", len(byName), len(c.Appearances))
	}
	primaries := 0
	for _, spec := range c.Appearances {
		a, ok := byName[spec.Name]
		if !ok {
			add("%s: not in the manifest", spec.Name)
			continue
		}
		r.Appearances++
		want := filepath.Clean(c.Path(spec.Output))
		if filepath.Clean(a.Output) != want {
			add("%s: manifest output %s, configured %s", spec.Name, a.Output, want)
		}
		switch a.Method {
		case "primary":
			primaries++
			if spec.Name != c.Primary {
				add("%s: listed as the primary appearance, configured primary is %s", spec.Name, c.Primary)
			}
		case "derived", "separate":
		default:
			add("%s: no output was produced (method %q)", spec.Name, a.Method)
			continue
		}
		if a.Draft != (m.Mode == ModeDraftUntagged) {
			add("%s: draft label does not match the manifest mode", spec.Name)
		}
		sum, size, err := digestFile(want)
		switch {
		case err != nil:
			add("%s: %v", spec.Name, err)
		case sum != a.SHA256 || size != a.Bytes:
			add("%s: %s changed since the render (sha256 %s, recorded %s)", spec.Name, want, sum, a.SHA256)
		}
		for name, g := range a.Gates {
			switch {
			case g.Status == "passed":
			case g.Status == "not-run" && name == "preflight" && c.Verify.PreflightManifest == "":
			case g.Status == "not-run" && name == "draft" && m.Mode == ModeDraftUntagged:
			default:
				add("%s: %s gate %s: %s", spec.Name, name, g.Status, g.Detail)
			}
		}
		if c.Verify.PreflightManifest != "" && a.Gates["preflight"].Status != "passed" {
			add("%s: preflight is configured but did not pass", spec.Name)
		}
		if a.Method == "derived" && a.Gates["edition"].Status != "passed" {
			add("%s: derived without a passed edition comparison against the primary", spec.Name)
		}
		if m.Derive == DeriveRoles && (a.Method == "derived" || a.Method == "primary") {
			if m.Roles == nil {
				add("%s: derived by role without a recorded role set", spec.Name)
			} else {
				if a.Gates[sentinelGate].Status != "passed" {
					add("%s: derived by role without a passed sentinel scan", spec.Name)
				}
				// Scan in any case, so an older manifest shows the leak itself.
				if pdf, err := os.ReadFile(want); err == nil {
					if leak := sentinelLeak(pdf, m.Roles.SentinelColors()); leak != "" {
						add("%s: %s", spec.Name, leak)
					}
				}
			}
		}
	}
	if derivedAny && primaries != 1 {
		add("derived outputs need exactly one primary output, found %d", primaries)
	}
	r.Passed = len(r.Findings) == 0
	return r, nil
}
