// Package service exposes typed, read-only application operations to adapters.
// A service is bound by its operator, not by individual requests.
package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"strings"

	"github.com/blackwell-systems/technical-book-toolkit/internal/document"
	"github.com/blackwell-systems/technical-book-toolkit/internal/evidence"
	"github.com/blackwell-systems/technical-book-toolkit/internal/quality"
	"github.com/blackwell-systems/technical-book-toolkit/internal/workspace"
)

type Code string

const (
	InvalidInput Code = "invalid_input"
	Denied       Code = "denied"
	Unavailable  Code = "unavailable"
	Stale        Code = "stale_snapshot"
	Canceled     Code = "canceled"
	Internal     Code = "infrastructure_error"
)

type Error struct {
	Code Code
	Err  error
}

func (e *Error) Error() string { return string(e.Code) + ": " + e.Err.Error() }
func (e *Error) Unwrap() error { return e.Err }

func issue(code Code, message string) error {
	return &Error{code, errors.New(message)}
}

func failure(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return &Error{Canceled, err}
	}
	return &Error{Internal, err}
}

type Capability string

const (
	ReadEvidence Capability = "read_evidence"
	ReadQuality  Capability = "read_quality"
	ReadSections Capability = "read_sections"
)

type Binding struct {
	Root         string
	Plan         string
	Run          string
	Capabilities []Capability
}

type Service struct {
	root workspace.Root
	plan string
	run  string
	caps map[Capability]bool
}

func canonical(p string) bool {
	return p != "" && p != "." && p != ".." && !path.IsAbs(p) &&
		path.Clean(p) == p && !strings.HasPrefix(p, "../") && !strings.ContainsAny(p, "\\\x00:")
}

// Open fixes the workspace, plan, run, and permissions for this instance.
// No query accepts an arbitrary filename or command.
func Open(b Binding) (*Service, error) {
	if !canonical(b.Plan) || !canonical(b.Run) {
		return nil, issue(InvalidInput, "canonical relative plan and run paths required")
	}
	root, err := workspace.Open(b.Root)
	if err != nil {
		return nil, failure(err)
	}
	for _, p := range []string{b.Plan, b.Run} {
		if _, err = root.Resolve("", p); err != nil {
			return nil, failure(err)
		}
	}
	s := &Service{root: root, plan: b.Plan, run: b.Run, caps: map[Capability]bool{}}
	for _, cap := range b.Capabilities {
		switch cap {
		case ReadEvidence, ReadQuality, ReadSections:
			s.caps[cap] = true
		default:
			return nil, issue(InvalidInput, "unknown capability")
		}
	}
	return s, nil
}

func (s *Service) allow(ctx context.Context, cap Capability) error {
	if err := ctx.Err(); err != nil {
		return failure(err)
	}
	if !s.caps[cap] {
		return issue(Denied, "operation not enabled")
	}
	return nil
}

func (s *Service) Evidence(ctx context.Context) (evidence.Result, error) {
	if err := s.allow(ctx, ReadEvidence); err != nil {
		return evidence.Result{}, err
	}
	r, err := evidence.VerifyContext(ctx, s.root, s.plan, s.run)
	return r, failure(err)
}

func (s *Service) Quality(ctx context.Context) (quality.Report, error) {
	if err := s.allow(ctx, ReadQuality); err != nil {
		return quality.Report{}, err
	}
	r, err := quality.SummarizeBoundContext(ctx, s.root, s.plan, s.run)
	return r, failure(err)
}

type Section struct {
	NodeIndex int    `json:"node_index"`
	Anchor    string `json:"anchor,omitempty"`
	Title     string `json:"title"`
	Path      string `json:"path,omitempty"`
	Line      *int   `json:"line,omitempty"`
	Precision string `json:"source_precision"`
}

type SectionRequest struct {
	Snapshot string `json:"snapshot,omitempty"`
	Offset   int    `json:"offset"`
	Limit    int    `json:"limit"`
}

type SectionPage struct {
	SchemaVersion int             `json:"schema_version"`
	Evidence      evidence.Result `json:"evidence"`
	Entry         string          `json:"entry,omitempty"`
	Sections      []Section       `json:"sections"`
	NextOffset    *int            `json:"next_offset,omitempty"`
	Total         int             `json:"total"`
}

// Sections returns only section metadata from the registered document snapshot.
// Source paths are labels from that snapshot, never file-read capabilities.
func (s *Service) Sections(ctx context.Context, req SectionRequest) (SectionPage, error) {
	r := SectionPage{SchemaVersion: 1, Sections: []Section{}}
	if err := s.allow(ctx, ReadSections); err != nil {
		return r, err
	}
	if req.Offset < 0 || req.Limit < 1 || req.Limit > 100 || (req.Offset > 0 && req.Snapshot == "") {
		return r, issue(InvalidInput, "limit 1–100, nonnegative offset, snapshot required for continuation")
	}
	first, err := evidence.VerifyContext(ctx, s.root, s.plan, s.run)
	if err != nil {
		return r, failure(err)
	}
	r.Evidence = first
	if first.Status != "current" {
		return r, nil
	}
	if req.Snapshot != "" && req.Snapshot != first.ReceiptSHA256 {
		return r, issue(Stale, "requested snapshot no longer current")
	}
	name, err := s.root.Resolve("", s.run+"/artifacts/document.json")
	if err != nil {
		return r, failure(err)
	}
	if !workspace.Regular(name) {
		if _, err := os.Lstat(name); os.IsNotExist(err) {
			return r, issue(Unavailable, "document snapshot not recorded")
		}
		return r, issue(Unavailable, "document snapshot is not a regular file")
	}
	d, err := document.Read(name)
	if err != nil {
		return r, failure(err)
	}
	if d.Parser == nil {
		return r, issue(Unavailable, "semantic parser snapshot required")
	}
	r.Entry = d.Entry
	for i, n := range d.Nodes {
		if err := ctx.Err(); err != nil {
			return SectionPage{}, failure(err)
		}
		if n.Kind != "section" {
			continue
		}
		if r.Total >= req.Offset && len(r.Sections) < req.Limit {
			for _, v := range []string{n.ID, n.Title, n.Path, d.Entry} {
				if len(v) > 4096 {
					return SectionPage{}, issue(Unavailable, "section metadata exceeds field limit")
				}
			}
			precision := "unknown"
			if n.Path != "" && n.Line != nil {
				precision = "block"
			}
			r.Sections = append(r.Sections, Section{i, n.ID, n.Title, n.Path, n.Line, precision})
		}
		r.Total++
	}
	if req.Offset > r.Total {
		return SectionPage{}, issue(InvalidInput, "offset exceeds section count")
	}
	if next := req.Offset + len(r.Sections); next < r.Total {
		r.NextOffset = &next
	}
	second, err := evidence.VerifyContext(ctx, s.root, s.plan, s.run)
	if err != nil {
		return SectionPage{}, failure(err)
	}
	if second.Status != "current" || second.ReceiptSHA256 != first.ReceiptSHA256 {
		if second.Status == "current" {
			second.Status = "stale"
			second.Findings = append(second.Findings, "receipt changed during query")
		}
		return SectionPage{SchemaVersion: 1, Evidence: second, Sections: []Section{}}, nil
	}
	return r, nil
}

// ErrorCode lets adapters map typed failures without parsing error strings.
func ErrorCode(err error) Code {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return Internal
}

// String identifies the operation boundary, not the private workspace path.
func (s *Service) String() string {
	return fmt.Sprintf("read-only service (%d capabilities)", len(s.caps))
}
