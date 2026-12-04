// Package authoring defines immutable, non-writing manuscript proposals.
// A proposal is not permission to edit, execute, approve or publish.
package authoring

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"path"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

const (
	MaxEdits        = 8
	MaxFileBytes    = 256 << 10
	MaxContentBytes = 1 << 20
	MaxRequestBytes = 2 << 20
)

var (
	ErrInvalid = errors.New("invalid authoring proposal")
	ErrDenied  = errors.New("authoring path not authorized")
	ErrStale   = errors.New("authoring source precondition changed")
	ErrLimit   = errors.New("authoring proposal exceeds resource limit")
)

var digestPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)
var segmentPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$`)

// Binding is trusted operator configuration, not a client request. The
// first contract intentionally excludes registries, examples and policies.
type Binding struct {
	publication string
	edition     string
	allowed     map[string]bool
}

func NewBinding(publication, edition string, allowed []string) (*Binding, error) {
	if !digestPattern.MatchString(publication) || !segmentPattern.MatchString(edition) || len(allowed) == 0 || len(allowed) > 1024 {
		return nil, ErrInvalid
	}
	b := &Binding{publication: publication, edition: edition, allowed: map[string]bool{}}
	folded := map[string]bool{}
	for _, name := range allowed {
		key := strings.ToLower(name)
		if !chapterPath(name) || folded[key] {
			return nil, ErrInvalid
		}
		folded[key] = true
		b.allowed[name] = true
	}
	return b, nil
}

// Allows is a lexical allowlist check, not a filesystem permission.
func (b *Binding) Allows(name string) bool { return b != nil && b.allowed[name] }

// chapterPath is deliberately portable and narrow. This is lexical policy,
// not a filesystem sandbox or evidence of the file's editorial purpose.
func chapterPath(name string) bool {
	return strings.HasPrefix(name, "chapters/") && strings.HasSuffix(name, ".adoc") && portablePath(name)
}

func portablePath(name string) bool {
	if len(name) > 512 || path.Clean(name) != name {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		if !segmentPattern.MatchString(part) || strings.HasSuffix(part, ".") {
			return false
		}
		// Exclude Windows reserved device names, including extensions.
		stem := strings.ToUpper(strings.SplitN(part, ".", 2)[0])
		switch stem {
		case "CON", "PRN", "AUX", "NUL", "COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9", "LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
			return false
		}
	}
	return true
}

type Edit struct {
	Path         string `json:"path"`
	BeforeSHA256 string `json:"before_sha256"`
	Replacement  string `json:"replacement"`
}

type Request struct {
	SchemaVersion int    `json:"schema_version"`
	BaseReceipt   string `json:"base_receipt_sha256"`
	Edits         []Edit `json:"edits"`
}

type Change struct {
	Path         string `json:"path"`
	BeforeSHA256 string `json:"before_sha256"`
	AfterSHA256  string `json:"after_sha256"`
	Before       string `json:"before"`
	After        string `json:"after"`
}

type Manifest struct {
	SchemaVersion int      `json:"schema_version"`
	Publication   string   `json:"publication"`
	Edition       string   `json:"edition"`
	BaseReceipt   string   `json:"base_receipt_sha256"`
	Changes       []Change `json:"changes"`
}

type Proposal struct {
	manifest  Manifest
	canonical []byte
	digest    string
}

func hash(raw []byte) string {
	h := sha256.Sum256(raw)
	return hex.EncodeToString(h[:])
}

func textContent(raw []byte) bool {
	return len(raw) <= MaxFileBytes && utf8.Valid(raw) && !strings.ContainsRune(string(raw), 0)
}

func validateRequest(req Request) error {
	if req.SchemaVersion != 1 || !digestPattern.MatchString(req.BaseReceipt) || len(req.Edits) == 0 {
		return ErrInvalid
	}
	if len(req.Edits) > MaxEdits {
		return ErrLimit
	}
	seen := map[string]bool{}
	total := 0
	for _, e := range req.Edits {
		// Fold case to avoid aliases on case-insensitive workspaces.
		key := strings.ToLower(e.Path)
		if !chapterPath(e.Path) || !digestPattern.MatchString(e.BeforeSHA256) || seen[key] {
			return ErrInvalid
		}
		seen[key] = true
		if len(e.Replacement) > MaxFileBytes {
			return ErrLimit
		}
		if !textContent([]byte(e.Replacement)) {
			return ErrInvalid
		}
		total += len(e.Replacement)
		if total > MaxContentBytes {
			return ErrLimit
		}
	}
	return nil
}

// Prepare consumes trusted, already-read source bytes. It does not read or
// write files or verify a publication receipt. Its caller must establish
// freshness and source identity through the evidence service before/after.
func Prepare(ctx context.Context, b *Binding, currentReceipt string, req Request, sources map[string][]byte) (*Proposal, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if b == nil || len(b.allowed) == 0 {
		return nil, ErrDenied
	}
	if err := validateRequest(req); err != nil {
		return nil, err
	}
	if currentReceipt != req.BaseReceipt {
		return nil, ErrStale
	}
	m := Manifest{SchemaVersion: 1, Publication: b.publication, Edition: b.edition, BaseReceipt: req.BaseReceipt, Changes: []Change{}}
	total := 0
	for _, e := range req.Edits {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !b.allowed[e.Path] {
			return nil, ErrDenied
		}
		raw, ok := sources[e.Path]
		if !ok {
			return nil, ErrStale
		}
		if len(raw) > MaxFileBytes {
			return nil, ErrLimit
		}
		if !textContent(raw) {
			return nil, ErrInvalid
		}
		if hash(raw) != e.BeforeSHA256 {
			return nil, ErrStale
		}
		after := hash([]byte(e.Replacement))
		if after == e.BeforeSHA256 {
			return nil, ErrInvalid
		}
		total += len(raw) + len(e.Replacement)
		if total > MaxContentBytes {
			return nil, ErrLimit
		}
		m.Changes = append(m.Changes, Change{Path: e.Path, BeforeSHA256: e.BeforeSHA256, AfterSHA256: after, Before: string(raw), After: e.Replacement})
	}
	sort.Slice(m.Changes, func(i, j int) bool { return m.Changes[i].Path < m.Changes[j].Path })
	raw, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	if len(raw) > MaxRequestBytes {
		return nil, ErrLimit
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return &Proposal{manifest: m, canonical: raw, digest: hash(raw)}, nil
}

func (p *Proposal) Digest() string { return p.digest }

func (p *Proposal) Manifest() Manifest {
	m := p.manifest
	m.Changes = append([]Change{}, m.Changes...)
	return m
}

func (p *Proposal) CanonicalJSON() []byte {
	return append([]byte{}, p.canonical...)
}

// Candidate returns only replacement bytes, after checking every source
// precondition. It never mutates sources or writes a candidate workspace.
// The operator must stage the entire candidate against the same baseline.
func (p *Proposal) Candidate(ctx context.Context, b *Binding, proposalDigest, currentReceipt string, sources map[string][]byte) (map[string][]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if p == nil || p.digest == "" || proposalDigest != p.digest {
		return nil, ErrInvalid
	}
	if b == nil || p.manifest.Publication != b.publication || p.manifest.Edition != b.edition {
		return nil, ErrDenied
	}
	if currentReceipt != p.manifest.BaseReceipt {
		return nil, ErrStale
	}
	out := make(map[string][]byte, len(p.manifest.Changes))
	for _, c := range p.manifest.Changes {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !b.allowed[c.Path] {
			return nil, ErrDenied
		}
		raw, ok := sources[c.Path]
		if len(raw) > MaxFileBytes {
			return nil, ErrLimit
		}
		if !ok || hash(raw) != c.BeforeSHA256 {
			return nil, ErrStale
		}
		out[c.Path] = []byte(c.After)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return out, nil
}
