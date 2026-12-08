// Package config loads the native toolkit's typed configuration.
package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/blackwell-systems/bibliomatics/internal/policy"
)

type Listing struct {
	Lines   int `json:"lines"`
	Columns int `json:"columns"`
	// Scope "tagged" also measures every tagged region in example registry
	// sources, not only listings an entry includes. Default "included".
	Scope string `json:"scope,omitempty"`
}
type Prose struct {
	NoEmDash  bool     `json:"no_em_dash"`
	Forbidden []string `json:"forbidden"`
}
type Config struct {
	policy.Config
	ParserImage string            `json:"parser_image"`
	Entries     []string          `json:"entries"`
	Attributes  map[string]string `json:"attributes"`
	Listing     Listing           `json:"listing"`
	Prose       Prose             `json:"prose"`
	Concepts    string            `json:"concepts"`
	Claims      string            `json:"claims"`
	Findings    string            `json:"findings"`
	// Reviews is an optional review registry (ED5). It records reviews of
	// exact section content; it is not acceptance or approval.
	Reviews               string                     `json:"reviews,omitempty"`
	Examples              string                     `json:"examples"`
	PlannedDestinations   string                     `json:"planned_destinations"`
	Baseline              string                     `json:"baseline"`
	Languages             map[string]json.RawMessage `json:"languages"`
	ExampleSourceSuffixes []string                   `json:"example_source_suffixes"`
	GlobalDependencies    []string                   `json:"global_dependencies"`
	GlobalPrefixes        []string                   `json:"global_prefixes"`
}

func Decode(data []byte) (Config, policy.Policy, error) {
	c := Config{Config: policy.Config{SchemaVersion: 1}, Listing: Listing{Lines: 30, Columns: 72}, ExampleSourceSuffixes: []string{".go", ".py", ".rs", ".java", ".js"}}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(&c); err != nil {
		return c, policy.Policy{}, err
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return c, policy.Policy{}, fmt.Errorf("unexpected trailing configuration data")
	}
	p, err := policy.New(c.Config)
	if err != nil {
		return c, p, err
	}
	if c.SchemaVersion != 1 {
		return c, p, fmt.Errorf("schema_version must be 1")
	}
	if len(c.Entries) == 0 {
		return c, p, fmt.Errorf("at least one manuscript entry required")
	}
	for _, entry := range c.Entries {
		if entry == "" {
			return c, p, fmt.Errorf("empty manuscript entry")
		}
	}
	if c.Listing.Scope != "" && c.Listing.Scope != "included" && c.Listing.Scope != "tagged" {
		return c, p, fmt.Errorf("listing scope must be included or tagged")
	}
	if c.Listing.Lines <= 0 || c.Listing.Columns <= 0 {
		return c, p, fmt.Errorf("listing limits must be positive")
	}
	if err := p.ValidateRequired(map[string]string{"concepts": c.Concepts, "claims": c.Claims, "findings": c.Findings, "examples": c.Examples}); err != nil {
		return c, p, err
	}
	return c, p, nil
}

func Read(path string) (Config, policy.Policy, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, policy.Policy{}, err
	}
	return Decode(data)
}
