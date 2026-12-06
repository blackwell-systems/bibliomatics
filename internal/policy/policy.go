// Package policy defines validation severities and explicit debt accounting.
package policy

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"

	"github.com/blackwell-systems/bibliomatics/internal/document"
)

type Severity string

const (
	Off     Severity = "off"
	Warning Severity = "warning"
	Error   Severity = "error"
)

var hard = map[string]bool{"integrity": true, "cross-reference": true, "example-execution": true}
var debt = map[string]bool{"prose": true, "listing-size": true, "alt-text": true, "concepts": true, "claims": true, "findings": true, "example-manifest": true, "unsupported-syntax": true}

type Config struct {
	SchemaVersion int                 `json:"schema_version"`
	Profile       string              `json:"profile"`
	Rules         map[string]Severity `json:"rules"`
}

type Policy struct {
	Name      string
	Rules     map[string]Severity
	Signature string
}

func hash(v any) string {
	// The native implementation uses Go's deterministic JSON encoding.
	// Pre-release Python fingerprints are not a supported interchange format.
	b, err := json.Marshal(v)
	if err != nil {
		panic(err) // Only internally constructed string/map values reach this helper.
	}
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

func New(c Config) (Policy, error) {
	if c.SchemaVersion != 0 && c.SchemaVersion != 1 {
		return Policy{}, fmt.Errorf("unsupported configuration schema version %d", c.SchemaVersion)
	}
	name := c.Profile
	if name == "" {
		name = "strict-v1"
	}
	rules := make(map[string]Severity)
	for k := range hard {
		rules[k] = Error
	}
	for k := range debt {
		rules[k] = Error
	}
	switch name {
	case "strict-v1":
	case "standard-v1":
		for _, k := range []string{"concepts", "claims", "example-manifest"} {
			rules[k] = Warning
		}
	case "compatibility-v1":
		for _, k := range []string{"prose", "listing-size", "alt-text", "unsupported-syntax"} {
			rules[k] = Warning
		}
		for _, k := range []string{"concepts", "claims", "findings", "example-manifest"} {
			rules[k] = Off
		}
	default:
		return Policy{}, fmt.Errorf("unknown versioned profile: %s", name)
	}
	for k, v := range c.Rules {
		if _, ok := rules[k]; !ok || (v != Off && v != Warning && v != Error) {
			return Policy{}, fmt.Errorf("invalid rule override: %s=%s", k, v)
		}
		if hard[k] && v != Error {
			return Policy{}, fmt.Errorf("integrity rule cannot be weakened: %s", k)
		}
		rules[k] = v
	}
	return Policy{Name: name, Rules: rules, Signature: hash(map[string]any{"profile": name, "rules": rules})}, nil
}

func (p Policy) ValidateRequired(registries map[string]string) error {
	var required []string
	switch p.Name {
	case "strict-v1":
		required = []string{"claims", "concepts", "examples", "findings"}
	case "standard-v1":
		required = []string{"findings"}
	}
	var missing []string
	for _, k := range required {
		if strings.TrimSpace(registries[k]) == "" {
			missing = append(missing, k)
		}
	}
	if len(missing) != 0 {
		return fmt.Errorf("required registry paths: %s", strings.Join(missing, ", "))
	}
	return nil
}

type Diagnostic struct {
	Rule     string   `json:"rule"`
	Severity Severity `json:"severity"`
	Where    string   `json:"where"`
	Message  string   `json:"message"`
	Anchor   string   `json:"anchor"`
	Source   string   `json:"source"`
}

var terminalLine = regexp.MustCompile(`:[0-9]+$`)
var fingerprintPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)

func (d Diagnostic) Fingerprint() string {
	return hash([]string{d.Rule, terminalLine.ReplaceAllString(d.Where, ""), d.Anchor, strings.Join(strings.Fields(d.Source), " "), d.Message})
}

type Row struct {
	Diagnostic
	Fingerprint string `json:"fingerprint"`
	Disposition string `json:"disposition"`
}

// CheckScope records what the check command requested, not an assertion that all work passed.
type CheckScope struct {
	ExamplesRequested     bool `json:"examples_requested"`
	ReleaseMode           bool `json:"release_mode"`
	ManuscriptUnavailable bool `json:"manuscript_unavailable,omitempty"`
}

type Report struct {
	SchemaVersion     int                         `json:"schema_version"`
	Profile           string                      `json:"profile"`
	PolicySignature   string                      `json:"policy_signature"`
	Diagnostics       []Row                       `json:"diagnostics"`
	StaleBaseline     []string                    `json:"stale_baseline"`
	Blocking          int                         `json:"blocking"`
	CheckScope        *CheckScope                 `json:"check_scope,omitempty"`
	PendingReferences []document.PlannedReference `json:"pending_references,omitempty"`
}

type Baseline struct {
	SchemaVersion   int            `json:"schema_version"`
	Profile         string         `json:"profile"`
	PolicySignature string         `json:"policy_signature"`
	Counts          map[string]int `json:"counts"`
}

func (b Baseline) Validate(p Policy) error {
	if b.SchemaVersion != 1 || b.Profile != p.Name || b.PolicySignature != p.Signature {
		return fmt.Errorf("baseline policy mismatch; review migration explicitly")
	}
	if b.Counts == nil {
		return fmt.Errorf("baseline counts required")
	}
	for k, n := range b.Counts {
		if !fingerprintPattern.MatchString(k) || n <= 0 {
			return fmt.Errorf("invalid baseline count")
		}
	}
	return nil
}

func ReadBaseline(path string, p Policy) (Baseline, error) {
	var b Baseline
	data, err := os.ReadFile(path)
	if err != nil {
		return b, err
	}
	if err := json.Unmarshal(data, &b); err != nil {
		return b, err
	}
	return b, b.Validate(p)
}

func WriteBaseline(path string, p Policy, ds []Diagnostic) error {
	b := Baseline{1, p.Name, p.Signature, make(map[string]int)}
	for _, d := range ds {
		if hard[d.Rule] || !debt[d.Rule] {
			return fmt.Errorf("cannot record baseline with integrity or unknown rule failures")
		}
		if p.Rules[d.Rule] != Off {
			b.Counts[d.Fingerprint()]++
		}
	}
	data, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(append(data, '\n'))
	closeErr := f.Close()
	if err != nil {
		return err
	}
	return closeErr
}

func Evaluate(p Policy, ds []Diagnostic, b *Baseline) (Report, error) {
	r := Report{SchemaVersion: 1, Profile: p.Name, PolicySignature: p.Signature, Diagnostics: []Row{}, StaleBaseline: []string{}}
	remaining := make(map[string]int)
	if b != nil {
		if err := b.Validate(p); err != nil {
			return r, err
		}
		for k, n := range b.Counts {
			remaining[k] = n
		}
	}
	for _, d := range ds {
		severity, ok := p.Rules[d.Rule]
		if !ok {
			return r, fmt.Errorf("unknown diagnostic rule: %s", d.Rule)
		}
		if severity == Off {
			continue
		}
		d.Severity = severity
		key := d.Fingerprint()
		row := Row{Diagnostic: d, Fingerprint: key, Disposition: "warning"}
		switch {
		case debt[d.Rule] && remaining[key] > 0:
			remaining[key]--
			row.Disposition = "baseline"
		case hard[d.Rule] || severity == Error || (b != nil && debt[d.Rule]):
			row.Disposition = "blocking"
			r.Blocking++
		}
		r.Diagnostics = append(r.Diagnostics, row)
	}
	for k, n := range remaining {
		if n > 0 {
			r.StaleBaseline = append(r.StaleBaseline, k)
		}
	}
	sort.Strings(r.StaleBaseline)
	r.Blocking += len(r.StaleBaseline)
	return r, nil
}
