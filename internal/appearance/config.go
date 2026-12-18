package appearance

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

// Modes of a render. Draft output has no structure tree.
const (
	ModeRelease       = "release"
	ModeDraftUntagged = "draft-untagged"
	DraftSuffix       = "-draft.pdf"

	EngineCLI    = "cli"
	EngineDriver = "driver"
	DeriveRoles  = "roles"
	// ResidueNarrow and ResidueFull are the in-page residue check modes.
	ResidueNarrow = "narrow"
	ResidueFull   = "full"
)

// Config is trusted operator input describing one edition's appearances.
// Relative paths are resolved against the configuration file's directory.
type Config struct {
	SchemaVersion int          `json:"schema_version"`
	Renderer      RendererSpec `json:"renderer"`
	Port          int          `json:"port"`
	Primary       string       `json:"primary"`
	Appearances   []Spec       `json:"appearances"`
	Lanes         int          `json:"lanes,omitempty"`
	// Derive "roles" (renderer driver only) lays out once with a sentinel
	// palette and derives every appearance by paint role.
	Derive string `json:"derive,omitempty"`
	// Residue selects the in-page residue check of derive "roles": "narrow"
	// (default) checks every inline value and style rule, plus the
	// computed non-color paint of elements when there are numeric or
	// keyword roles; the printed-PDF sentinel scan then catches any color
	// left only in computed styles, after printing. "full" also walks the
	// computed color paint of every element and of its ::marker,
	// ::before, ::after and ::first-letter boxes before printing.
	Residue string `json:"residue,omitempty"`
	Mode    string `json:"mode,omitempty"`
	// CLIArgs are passed to every build, derived or separate, before -o.
	CLIArgs []string     `json:"cli_args,omitempty"`
	Verify  VerifyConfig `json:"verify,omitempty"`

	base   string
	digest string
}

// RendererSpec locates the consumer's pinned renderer installation.
type RendererSpec struct {
	// Dir is the node_modules directory holding @vivliostyle/cli.
	Dir     string `json:"dir"`
	Browser string `json:"browser"`
	Node    string `json:"node,omitempty"`
	// TimeoutSeconds is passed to the CLI's --timeout (it rejects zero).
	TimeoutSeconds int `json:"timeout_seconds,omitempty"`
	// Driver selects how pages are laid out and printed: "cli" (default,
	// the Vivliostyle CLI with the appearances hook) or "driver" (research
	// preview: the unmodified viewer driven by bibliomatics, every
	// appearance rendered separately in one persistent browser).
	Driver string `json:"driver,omitempty"`
}

// Spec is one appearance: the converted entry HTML that a separate render of
// that appearance would consume, and where its PDF goes.
type Spec struct {
	Name   string `json:"name"`
	Entry  string `json:"entry"`
	Output string `json:"output"`
}

// VerifyConfig names optional production gates.
type VerifyConfig struct {
	// PreflightManifest is a pdf-verify manifest applied to every output.
	PreflightManifest string `json:"preflight_manifest,omitempty"`
}

var namePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

// ReadConfig parses and validates a configuration file.
func ReadConfig(name string) (*Config, error) {
	b, err := os.ReadFile(name)
	if err != nil {
		return nil, err
	}
	var c Config
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return nil, fmt.Errorf("appearances config: %w", err)
	}
	abs, err := filepath.Abs(name)
	if err != nil {
		return nil, err
	}
	c.base = filepath.Dir(abs)
	sum := sha256.Sum256(b)
	c.digest = hex.EncodeToString(sum[:])
	if err := c.validate(); err != nil {
		return nil, fmt.Errorf("appearances config: %w", err)
	}
	return &c, nil
}

// Path resolves a configured path against the configuration's directory.
func (c *Config) Path(p string) string {
	if p == "" || filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(c.base, filepath.FromSlash(p))
}

func (c *Config) validate() error {
	if c.SchemaVersion != 1 {
		return fmt.Errorf("schema_version must be 1")
	}
	if c.Renderer.Dir == "" || c.Renderer.Browser == "" {
		return fmt.Errorf("renderer.dir and renderer.browser are required")
	}
	if c.Renderer.Driver == "" {
		c.Renderer.Driver = EngineCLI
	}
	if c.Renderer.Driver != EngineCLI && c.Renderer.Driver != EngineDriver {
		return fmt.Errorf("renderer.driver must be %q or %q", EngineCLI, EngineDriver)
	}
	if c.Derive != "" && c.Derive != DeriveRoles {
		return fmt.Errorf("derive must be %q or empty", DeriveRoles)
	}
	if c.Derive == DeriveRoles && c.Renderer.Driver != EngineDriver {
		return fmt.Errorf("derive %q needs renderer.driver %q", DeriveRoles, EngineDriver)
	}
	if c.Residue != "" && c.Residue != ResidueNarrow && c.Residue != ResidueFull {
		return fmt.Errorf("residue must be %q or %q", ResidueNarrow, ResidueFull)
	}
	if c.Residue != "" && c.Derive != DeriveRoles {
		return fmt.Errorf("residue applies to derive %q only", DeriveRoles)
	}
	if c.Renderer.Node == "" {
		c.Renderer.Node = "node"
	}
	if c.Renderer.TimeoutSeconds == 0 {
		c.Renderer.TimeoutSeconds = 2147483
	}
	if c.Renderer.TimeoutSeconds < 1 || c.Renderer.TimeoutSeconds > 2147483 {
		return fmt.Errorf("renderer.timeout_seconds must be between 1 and 2147483")
	}
	if c.Port < 1024 || c.Port > 65535 {
		return fmt.Errorf("port must be between 1024 and 65535")
	}
	if c.Lanes == 0 {
		c.Lanes = 1
	}
	if c.Lanes < 1 || c.Lanes > 4 {
		return fmt.Errorf("lanes must be between 1 and 4")
	}
	if c.Mode == "" {
		c.Mode = ModeRelease
	}
	if c.Mode != ModeRelease && c.Mode != ModeDraftUntagged {
		return fmt.Errorf("mode must be %q or %q", ModeRelease, ModeDraftUntagged)
	}
	if len(c.Appearances) < 2 {
		return fmt.Errorf("at least two appearances are required")
	}
	names, outputs := map[string]bool{}, map[string]bool{}
	for _, a := range c.Appearances {
		if !namePattern.MatchString(a.Name) {
			return fmt.Errorf("appearance name %q must be lowercase letters, digits and hyphens", a.Name)
		}
		if names[a.Name] {
			return fmt.Errorf("duplicate appearance %q", a.Name)
		}
		names[a.Name] = true
		if a.Entry == "" || !strings.HasSuffix(strings.ToLower(a.Entry), ".html") {
			return fmt.Errorf("appearance %q needs an entry HTML file", a.Name)
		}
		if !strings.HasSuffix(a.Output, ".pdf") {
			return fmt.Errorf("appearance %q output must end in .pdf", a.Name)
		}
		if c.Mode == ModeDraftUntagged && !strings.HasSuffix(a.Output, DraftSuffix) {
			return fmt.Errorf("draft-untagged output %q must end in %s", a.Output, DraftSuffix)
		}
		out := filepath.Clean(c.Path(a.Output))
		if outputs[out] {
			return fmt.Errorf("duplicate output %s", a.Output)
		}
		outputs[out] = true
	}
	if !names[c.Primary] {
		return fmt.Errorf("primary %q is not an appearance", c.Primary)
	}
	for _, arg := range c.CLIArgs {
		switch strings.SplitN(arg, "=", 2)[0] {
		case "-o", "--output", "--port", "--executable-browser", "--timeout", "-c", "--config", "--browser-url":
			return fmt.Errorf("cli_args must not set %s; it is set by the command", arg)
		}
	}
	return nil
}

// Command resolves a configured executable: a bare name is looked up on
// PATH, anything with a path separator is a path relative to the
// configuration's directory.
func (c *Config) Command(name string) string {
	if !strings.ContainsRune(name, '/') && !strings.ContainsRune(name, filepath.Separator) {
		if found, err := exec.LookPath(name); err == nil {
			return found
		}
		return name
	}
	return c.Path(name)
}

// Appearance returns the named appearance.
func (c *Config) Appearance(name string) Spec {
	for _, a := range c.Appearances {
		if a.Name == name {
			return a
		}
	}
	return Spec{}
}
