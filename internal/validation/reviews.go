package validation

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"

	"github.com/blackwell-systems/bibliomatics/internal/document"
)

// ReviewSection binds a review to one section's content when it was
// reviewed, by the versioned fingerprint `reviews fingerprint` emits.
type ReviewSection struct {
	Anchor  string `json:"anchor"`
	Version string `json:"version"`
	SHA256  string `json:"sha256"`
}

// ReviewAsset binds a review to the bytes of a file a section shows, such
// as a figure, which the snapshot does not contain.
type ReviewAsset struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

// ReviewObservation is what a review saw of a finding at review time. The
// finding's current status stays in the findings registry.
type ReviewObservation struct {
	ID       string `json:"id"`
	Observed string `json:"observed"`
}

// ReviewRecord is a recorded review of exact section content. It records
// who said what about which content; it is not acceptance or approval, and
// the method is never authenticated.
type ReviewRecord struct {
	ID       string              `json:"id"`
	Revision string              `json:"revision"`
	Role     string              `json:"role"`
	Method   string              `json:"method"`
	Evidence string              `json:"evidence"`
	Sections []ReviewSection     `json:"sections"`
	Assets   []ReviewAsset       `json:"assets,omitempty"`
	Findings []ReviewObservation `json:"findings,omitempty"`
}

// ReviewMethods are the recorded review methods. None of them is approval.
var ReviewMethods = map[string]bool{"human": true, "ai-assisted": true, "automated": true}

// ValidRevision reports whether s is a commit ID as recorded by reviews and
// claim bindings: 7 to 64 lowercase hexadecimal characters.
func ValidRevision(s string) bool { return revisionLabel.MatchString(s) }

var (
	revisionLabel = regexp.MustCompile(`^[0-9a-f]{7,64}$`)
	sha256Hex     = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// DecodeReviews reads a review registry strictly: unknown fields, trailing
// data and a non-array document are errors, not ignored input.
func DecodeReviews(data []byte) ([]ReviewRecord, error) {
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	var rows []ReviewRecord
	if err := d.Decode(&rows); err != nil {
		return nil, err
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return nil, fmt.Errorf("trailing data after the review registry")
	}
	if rows == nil {
		return nil, fmt.Errorf("review registry must contain a row array")
	}
	return rows, nil
}

// ReviewIssues applies the review registry's integrity rules. isAnchor and
// isSection describe the current snapshot: an anchor that no longer exists
// is history (freshness reports it missing), but an existing anchor that is
// not a section is an error. knownFinding is nil when no findings registry
// is available, in which case finding references are an issue rather than
// silently accepted. A cited finding must stay in the registry; close it
// rather than delete it.
func ReviewIssues(rows []ReviewRecord, isAnchor, isSection func(string) bool, knownFinding func(string) bool) []EditorialIssue {
	issues := []EditorialIssue{}
	seen := map[string]bool{}
	for i, r := range rows {
		add := func(message string) {
			where := r.ID
			if where == "" {
				where = "reviews"
			}
			issues = append(issues, EditorialIssue{i, where, message})
		}
		if r.ID == "" || seen[r.ID] {
			add("missing or duplicate review ID " + r.ID)
		}
		seen[r.ID] = true
		if !revisionLabel.MatchString(r.Revision) {
			add("revision must be a lowercase hexadecimal commit ID")
		}
		if strings.TrimSpace(r.Role) == "" || strings.TrimSpace(r.Evidence) == "" {
			add("role and evidence required")
		}
		if !ReviewMethods[r.Method] {
			add("method must be human, ai-assisted or automated")
		}
		if len(r.Sections) == 0 {
			add("at least one reviewed section required")
		}
		anchors := map[string]bool{}
		for _, s := range r.Sections {
			switch {
			case anchors[s.Anchor]:
				add("section listed twice: " + s.Anchor)
			case s.Anchor == "" || (isAnchor(s.Anchor) && !isSection(s.Anchor)):
				add("not a section anchor: " + s.Anchor)
			case s.Version != document.SectionFingerprintVersion:
				add("unsupported section fingerprint version for " + s.Anchor)
			case !sha256Hex.MatchString(s.SHA256):
				add("invalid section fingerprint for " + s.Anchor)
			}
			anchors[s.Anchor] = true
		}
		paths := map[string]bool{}
		for _, a := range r.Assets {
			if a.Path == "" || paths[a.Path] || !sha256Hex.MatchString(a.SHA256) {
				add("missing, repeated or invalid asset digest " + a.Path)
			}
			paths[a.Path] = true
		}
		ids := map[string]bool{}
		for _, f := range r.Findings {
			switch {
			case f.ID == "" || ids[f.ID]:
				add("missing or repeated finding " + f.ID)
			case f.Observed != "open" && f.Observed != "resolved" && f.Observed != "accepted":
				add("observed finding status must be open, resolved or accepted: " + f.ID)
			case knownFinding == nil:
				add("finding references need the findings registry: " + f.ID)
			case !knownFinding(f.ID):
				add("unknown finding " + f.ID)
			}
			ids[f.ID] = true
		}
	}
	return issues
}

// SectionAssetPath is the root-relative file a section shows, if local.
func SectionAssetPath(entry string, a document.SectionAsset) (string, bool) {
	return document.AssetPath(entry, a.ImagesDir, a.Target)
}

// Reviews validates the configured review registry, when there is one, with
// the same rules as document --reviews. Freshness is a projection, not a
// check failure: changed content is ordinary editing.
func (c *Check) Reviews() {
	if c.Config.Reviews == "" {
		return
	}
	p, err := c.Root.Resolve("", c.Config.Reviews)
	if err != nil {
		c.integrity("reviews", err.Error())
		return
	}
	data, err := os.ReadFile(p)
	if err != nil {
		c.integrity("reviews", fmt.Sprintf("invalid review registry: %v", err))
		return
	}
	rows, err := DecodeReviews(data)
	if err != nil {
		c.integrity("reviews", fmt.Sprintf("invalid review registry: %v", err))
		return
	}
	var known func(string) bool
	if c.Config.Findings != "" {
		findings := []EditorialEntry{}
		if e := readRegistry(c, c.Config.Findings, &findings); e == nil {
			ids := map[string]bool{}
			for _, f := range findings {
				ids[f.ID] = true
			}
			known = func(id string) bool { return ids[id] }
		}
	}
	for _, issue := range ReviewIssues(rows, func(a string) bool { _, ok := c.IDs[a]; return ok }, func(a string) bool { return c.sections[a] }, known) {
		c.integrity(issue.Where, issue.Message)
	}
}
