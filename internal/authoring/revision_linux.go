//go:build linux

package authoring

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const MaxRevisions = 1024
const maxRevisionRecord = 4096

var ErrRevisionConflict = errors.New("revision head or transaction identity conflicts")
var ErrRevisionCorrupt = errors.New("revision history is incomplete or invalid")

// RevisionLedger is a private, Linux-only metadata transaction primitive.
// It does not retain revision content, verify decisions, grant apply
// authority, or select a runnable publication. Its caller must establish
// these independently before exposing a real publication pointer.
type RevisionLedger struct {
	dir         string
	publication string
	edition     string
	baseline    string
}

func OpenRevisionLedger(dir, publication, edition, baseline string) (*RevisionLedger, error) {
	if !filepath.IsAbs(dir) || !digestPattern.MatchString(publication) ||
		!segmentPattern.MatchString(edition) || !digestPattern.MatchString(baseline) {
		return nil, ErrInvalid
	}
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(resolved)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return nil, ErrDenied
	}
	return &RevisionLedger{dir: resolved, publication: publication, edition: edition, baseline: baseline}, nil
}

type RevisionRecord struct {
	SchemaVersion int    `json:"schema_version"`
	Publication   string `json:"publication"`
	Edition       string `json:"edition"`
	Generation    int    `json:"generation"`
	ParentRecord  string `json:"parent_record_sha256,omitempty"`
	Revision      string `json:"revision_sha256"`
	Decision      string `json:"decision_sha256,omitempty"`
}

type RevisionHead struct {
	Record RevisionRecord `json:"record"`
	Digest string         `json:"record_sha256"`
}

type RevisionCommit struct {
	Head   RevisionHead `json:"committed"`
	Replay bool         `json:"replay"`
}

func revisionFilename(generation int) string {
	return fmt.Sprintf("%08d.json", generation)
}

func revisionBytes(r RevisionRecord) ([]byte, error) {
	raw, err := json.Marshal(r)
	if err != nil {
		return nil, err
	}
	if len(raw) > maxRevisionRecord {
		return nil, ErrLimit
	}
	return raw, nil
}

func revisionDirSync(dir string) error {
	f, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}

// history reads a bounded contiguous chain. Temporary files are never
// records. A malformed record, gap or unrelated entry fails closed.
func (s *RevisionLedger) history(ctx context.Context) ([]RevisionHead, error) {
	if s == nil {
		return nil, ErrDenied
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	dir, err := os.Open(s.dir)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	entries, err := dir.ReadDir(2*MaxRevisions + 1)
	if err != nil && err != io.EOF {
		return nil, err
	}
	if len(entries) > 2*MaxRevisions {
		return nil, ErrLimit
	}
	names := []string{}
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if strings.HasPrefix(entry.Name(), ".revision-") && entry.Type().IsRegular() {
			continue
		}
		if !entry.Type().IsRegular() {
			return nil, ErrRevisionCorrupt
		}
		names = append(names, entry.Name())
	}
	sort.Strings(names)
	if len(names) > MaxRevisions {
		return nil, ErrLimit
	}
	chain := make([]RevisionHead, 0, len(names))
	seen := map[string]bool{}
	decisions := map[string]bool{}
	for i, name := range names {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if name != revisionFilename(i) {
			return nil, ErrRevisionCorrupt
		}
		raw, err := readStageFile(filepath.Join(s.dir, name), maxRevisionRecord)
		if err != nil {
			return nil, err
		}
		var record RevisionRecord
		if err := json.Unmarshal(raw, &record); err != nil {
			return nil, ErrRevisionCorrupt
		}
		canonical, err := revisionBytes(record)
		if err != nil || !bytes.Equal(raw, canonical) || record.SchemaVersion != 1 ||
			record.Publication != s.publication || record.Edition != s.edition ||
			record.Generation != i || !digestPattern.MatchString(record.Revision) || seen[record.Revision] {
			return nil, ErrRevisionCorrupt
		}
		if i == 0 {
			if record.ParentRecord != "" || record.Decision != "" || record.Revision != s.baseline {
				return nil, ErrRevisionCorrupt
			}
		} else if record.ParentRecord != chain[i-1].Digest || !digestPattern.MatchString(record.Decision) || decisions[record.Decision] {
			return nil, ErrRevisionCorrupt
		}
		seen[record.Revision] = true
		if i > 0 {
			decisions[record.Decision] = true
		}
		chain = append(chain, RevisionHead{Record: record, Digest: hash(raw)})
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return chain, nil
}

// Head is a recorded metadata head, not an executable revision. A reader
// may observe a valid prefix while another process commits the next entry.
func (s *RevisionLedger) Head(ctx context.Context) (RevisionHead, error) {
	chain, err := s.history(ctx)
	if err != nil {
		return RevisionHead{}, err
	}
	if len(chain) == 0 {
		return RevisionHead{}, ErrRevisionCorrupt
	}
	return chain[len(chain)-1], nil
}

func (s *RevisionLedger) Initialize(ctx context.Context) (RevisionCommit, error) {
	if s == nil {
		return RevisionCommit{}, ErrDenied
	}
	record := RevisionRecord{SchemaVersion: 1, Publication: s.publication, Edition: s.edition, Revision: s.baseline}
	chain, err := s.history(ctx)
	if err != nil {
		return RevisionCommit{}, err
	}
	if len(chain) > 0 {
		return s.replay(chain[0], record)
	}
	return s.commit(ctx, record)
}

// Advance compares an exact previously observed head identity. A replay
// of an already committed transaction returns that historical record,
// not a claim that it is still the head. No rollback or apply authority
// is conveyed by this metadata-only API.
func (s *RevisionLedger) Advance(ctx context.Context, expected RevisionHead, revision, decision string) (RevisionCommit, error) {
	if s == nil || !digestPattern.MatchString(expected.Digest) || !digestPattern.MatchString(revision) ||
		!digestPattern.MatchString(decision) || expected.Record.Generation < 0 ||
		expected.Record.Generation >= MaxRevisions-1 {
		return RevisionCommit{}, ErrInvalid
	}
	chain, err := s.history(ctx)
	if err != nil {
		return RevisionCommit{}, err
	}
	i := expected.Record.Generation
	if i >= len(chain) || chain[i] != expected {
		return RevisionCommit{}, ErrRevisionConflict
	}
	record := RevisionRecord{SchemaVersion: 1, Publication: s.publication, Edition: s.edition,
		Generation: i + 1, ParentRecord: expected.Digest, Revision: revision, Decision: decision}
	if len(chain) > i+1 {
		return s.replay(chain[i+1], record)
	}
	for _, entry := range chain {
		if entry.Record.Revision == revision || entry.Record.Decision == decision {
			return RevisionCommit{}, ErrRevisionConflict
		}
	}
	return s.commit(ctx, record)
}

func (s *RevisionLedger) replay(existing RevisionHead, record RevisionRecord) (RevisionCommit, error) {
	if existing.Record != record {
		return RevisionCommit{}, ErrRevisionConflict
	}
	if err := revisionDirSync(s.dir); err != nil {
		return RevisionCommit{}, err
	}
	return RevisionCommit{Head: existing, Replay: true}, nil
}

func (s *RevisionLedger) commit(ctx context.Context, record RevisionRecord) (RevisionCommit, error) {
	raw, err := revisionBytes(record)
	if err != nil {
		return RevisionCommit{}, err
	}
	f, err := os.CreateTemp(s.dir, ".revision-")
	if err != nil {
		return RevisionCommit{}, err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(raw)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return RevisionCommit{}, err
	}
	if closeErr != nil {
		return RevisionCommit{}, closeErr
	}
	if err := ctx.Err(); err != nil {
		return RevisionCommit{}, err
	}
	target := filepath.Join(s.dir, revisionFilename(record.Generation))
	if err := os.Link(f.Name(), target); err != nil {
		if !os.IsExist(err) {
			return RevisionCommit{}, err
		}
		existing, err := readStageFile(target, maxRevisionRecord)
		if err != nil {
			return RevisionCommit{}, err
		}
		if !bytes.Equal(existing, raw) {
			return RevisionCommit{}, ErrRevisionConflict
		}
		return s.replay(RevisionHead{Record: record, Digest: hash(existing)}, record)
	}
	// Link is the logical commit point. If sync fails the outcome is
	// uncertain; exact replay must be used before issuing another commit.
	if err := revisionDirSync(s.dir); err != nil {
		return RevisionCommit{}, err
	}
	return RevisionCommit{Head: RevisionHead{Record: record, Digest: hash(raw)}}, nil
}
