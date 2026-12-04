package authoring

import (
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	MaxStageEntries = 4096
	MaxStageFile    = 16 << 20
	MaxStageBytes   = 64 << 20
)

// RevisionManifest describes a private, non-executable copy of recorded
// input bytes. It is not a complete checkout, receipt or approval.
type RevisionManifest struct {
	SchemaVersion int               `json:"schema_version"`
	Publication   string            `json:"publication"`
	Edition       string            `json:"edition"`
	BaseReceipt   string            `json:"base_receipt_sha256"`
	Proposal      string            `json:"proposal_sha256"`
	PlanSHA256    string            `json:"plan_sha256"`
	Inputs        map[string]string `json:"inputs"`
}

// Stage records the exact candidate input manifest last. The unique
// directory is not published by any pointer. Interrupted attempts may leave
// incomplete scratch directories, which have no authority.
type Stage struct {
	Directory string
	Digest    string
}

func stagePath(name string) bool {
	// Same portable segment restrictions as proposals, without the chapter
	// prefix. Reject hidden/control paths in this initial staging profile.
	return portablePath(name)
}

func stageLayout(inputs map[string]string) (map[string]string, error) {
	if len(inputs) == 0 || len(inputs) > MaxStageEntries {
		return nil, ErrLimit
	}
	layout := map[string]string{}
	fold := map[string]string{}
	// Record names and ancestor spellings first. Absent optional paths
	// participate in alias checks but do not manufacture directories.
	for name, value := range inputs {
		if !stagePath(name) || (value != "directory" && value != "absent" && !digestPattern.MatchString(value)) {
			return nil, ErrInvalid
		}
		for p := name; p != "."; p = filepath.ToSlash(filepath.Dir(p)) {
			key := strings.ToLower(p)
			if old, ok := fold[key]; ok && old != p {
				return nil, ErrInvalid
			}
			fold[key] = p
			if len(fold) > MaxStageEntries {
				return nil, ErrLimit
			}
		}
		layout[name] = value
	}
	for name, value := range inputs {
		for p := filepath.ToSlash(filepath.Dir(name)); p != "."; p = filepath.ToSlash(filepath.Dir(p)) {
			if old, ok := layout[p]; ok && old != "directory" {
				return nil, ErrInvalid
			}
			if value != "absent" {
				layout[p] = "directory"
			}
		}
	}
	return layout, nil
}

// StageInputs accepts an exact trusted snapshot of all recorded input
// bytes, not arbitrary agent-supplied source paths. The parent must be a
// private operator-selected directory outside the source checkout. The
// service verifies that boundary; this package has no source root.
func StageInputs(ctx context.Context, parent string, b *Binding, p *Proposal, proposalDigest, receipt, planDigest string, recorded map[string]string, sources map[string][]byte) (Stage, error) {
	if err := ctx.Err(); err != nil {
		return Stage{}, err
	}
	if !filepath.IsAbs(parent) || !digestPattern.MatchString(planDigest) {
		return Stage{}, ErrInvalid
	}
	layout, total, err := validateStageSources(ctx, recorded, sources)
	if err != nil {
		return Stage{}, err
	}
	changes, err := p.Candidate(ctx, b, proposalDigest, receipt, sources)
	if err != nil {
		return Stage{}, err
	}
	m := p.Manifest()
	inputs := make(map[string]string, len(recorded))
	for name, value := range recorded {
		inputs[name] = value
	}
	for name, replacement := range changes {
		total += len(replacement) - len(sources[name])
		inputs[name] = hash(replacement)
	}
	if total > MaxStageBytes {
		return Stage{}, ErrLimit
	}
	manifest := RevisionManifest{SchemaVersion: 1, Publication: m.Publication, Edition: m.Edition, BaseReceipt: receipt, Proposal: proposalDigest, PlanSHA256: planDigest, Inputs: inputs}
	return writeStage(ctx, parent, manifest, layout, sources, changes)
}

// StageBaselineInputs captures the exact recorded baseline without a
// proposal. The trusted caller establishes source and receipt freshness.
func StageBaselineInputs(ctx context.Context, parent string, b *Binding, receipt, planDigest string, recorded map[string]string, sources map[string][]byte) (Stage, error) {
	if err := ctx.Err(); err != nil {
		return Stage{}, err
	}
	if b == nil || !filepath.IsAbs(parent) || !digestPattern.MatchString(receipt) || !digestPattern.MatchString(planDigest) {
		return Stage{}, ErrInvalid
	}
	layout, _, err := validateStageSources(ctx, recorded, sources)
	if err != nil {
		return Stage{}, err
	}
	inputs := make(map[string]string, len(recorded))
	for name, value := range recorded {
		inputs[name] = value
	}
	manifest := RevisionManifest{SchemaVersion: 1, Publication: b.publication, Edition: b.edition, BaseReceipt: receipt, PlanSHA256: planDigest, Inputs: inputs}
	return writeStage(ctx, parent, manifest, layout, sources, nil)
}

func validateStageSources(ctx context.Context, recorded map[string]string, sources map[string][]byte) (map[string]string, int, error) {
	layout, err := stageLayout(recorded)
	if err != nil {
		return nil, 0, err
	}
	total, files := 0, 0
	for name, want := range recorded {
		if err := ctx.Err(); err != nil {
			return nil, 0, err
		}
		raw, exists := sources[name]
		if want == "directory" || want == "absent" {
			if exists {
				return nil, 0, ErrInvalid
			}
			continue
		}
		if len(raw) > MaxStageFile || len(raw) > MaxStageBytes-total {
			return nil, 0, ErrLimit
		}
		if !exists || hash(raw) != want {
			return nil, 0, ErrStale
		}
		files++
		total += len(raw)
	}
	if files != len(sources) {
		return nil, 0, ErrInvalid
	}
	return layout, total, nil
}

func writeStage(ctx context.Context, parent string, manifest RevisionManifest, layout map[string]string, sources, changes map[string][]byte) (Stage, error) {
	raw, err := json.Marshal(manifest)
	if err != nil {
		return Stage{}, err
	}
	dir, err := os.MkdirTemp(parent, "candidate-")
	if err != nil {
		return Stage{}, err
	}
	ok := false
	defer func() {
		if !ok {
			_ = os.RemoveAll(dir)
		}
	}()
	root := filepath.Join(dir, "workspace")
	if err := os.Mkdir(root, 0700); err != nil {
		return Stage{}, err
	}
	names := make([]string, 0, len(layout))
	for name := range layout {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if err := ctx.Err(); err != nil {
			return Stage{}, err
		}
		target := filepath.Join(root, filepath.FromSlash(name))
		switch layout[name] {
		case "directory":
			if err := os.Mkdir(target, 0700); err != nil {
				return Stage{}, err
			}
		case "absent":
		default:
			data := sources[name]
			if replacement, exists := changes[name]; exists {
				data = replacement
			}
			if err := os.WriteFile(target, data, 0600); err != nil {
				return Stage{}, err
			}
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), raw, 0600); err != nil {
		return Stage{}, err
	}
	stage := Stage{Directory: dir, Digest: hash(raw)}
	if _, err := verifyStage(ctx, stage); err != nil {
		return Stage{}, err
	}
	ok = true
	return stage, nil
}

func readStageFile(name string, limit int64) ([]byte, error) {
	info, err := os.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return nil, ErrInvalid
	}
	file, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, limit+1))
	if int64(len(raw)) > limit {
		return nil, ErrLimit
	}
	return raw, err
}

// VerifyStage rejects modified, additional, missing or nonregular files.
// The caller pins the expected manifest digest independently. This is
// trusted-local byte integrity, not crash durability or hostile-writer safety.
func VerifyStage(ctx context.Context, stage Stage) (RevisionManifest, error) {
	m, err := verifyStage(ctx, stage)
	if err != nil {
		return RevisionManifest{}, err
	}
	if m.Proposal == "" {
		return RevisionManifest{}, ErrInvalid
	}
	return m, nil
}

// VerifyBaselineStage requires an exact baseline manifest, not a proposal.
func VerifyBaselineStage(ctx context.Context, stage Stage) (RevisionManifest, error) {
	m, err := verifyStage(ctx, stage)
	if err != nil {
		return RevisionManifest{}, err
	}
	if m.Proposal != "" {
		return RevisionManifest{}, ErrInvalid
	}
	return m, nil
}

func verifyStage(ctx context.Context, stage Stage) (RevisionManifest, error) {
	var m RevisionManifest
	if err := ctx.Err(); err != nil {
		return m, err
	}
	if !digestPattern.MatchString(stage.Digest) || !filepath.IsAbs(stage.Directory) {
		return m, ErrInvalid
	}
	info, err := os.Lstat(stage.Directory)
	if err != nil || !info.IsDir() {
		return m, ErrInvalid
	}
	entries, err := os.ReadDir(stage.Directory)
	if err != nil || len(entries) != 2 {
		return m, ErrInvalid
	}
	raw, err := readStageFile(filepath.Join(stage.Directory, "manifest.json"), 4<<20)
	if err != nil {
		return m, err
	}
	m, err = decodeRevisionManifest(raw, stage.Digest)
	if err != nil {
		return RevisionManifest{}, err
	}
	layout, err := stageLayout(m.Inputs)
	if err != nil {
		return RevisionManifest{}, err
	}
	root := filepath.Join(stage.Directory, "workspace")
	info, err = os.Lstat(root)
	if err != nil || !info.IsDir() {
		return RevisionManifest{}, ErrInvalid
	}
	total := 0
	err = filepath.WalkDir(root, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if name == root {
			return nil
		}
		rel, err := filepath.Rel(root, name)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		want, exists := layout[rel]
		if !exists || want == "absent" {
			return ErrStale
		}
		delete(layout, rel)
		if entry.IsDir() {
			if want != "directory" {
				return ErrStale
			}
			return nil
		}
		data, err := readStageFile(name, int64(min(MaxStageFile, MaxStageBytes-total)))
		if err != nil {
			return err
		}
		total += len(data)
		if hash(data) != want {
			return ErrStale
		}
		return nil
	})
	if err != nil {
		return RevisionManifest{}, err
	}
	for _, want := range layout {
		if want != "absent" {
			return RevisionManifest{}, ErrStale
		}
	}
	if err := ctx.Err(); err != nil {
		return RevisionManifest{}, err
	}
	return m, nil
}

func decodeRevisionManifest(raw []byte, digest string) (RevisionManifest, error) {
	var m RevisionManifest
	if len(raw) > 4<<20 {
		return m, ErrLimit
	}
	if hash(raw) != digest || json.Unmarshal(raw, &m) != nil {
		return RevisionManifest{}, ErrStale
	}
	canonical, err := json.Marshal(m)
	if err != nil || string(canonical) != string(raw) || m.SchemaVersion != 1 ||
		!digestPattern.MatchString(m.Publication) || !segmentPattern.MatchString(m.Edition) ||
		!digestPattern.MatchString(m.BaseReceipt) || (m.Proposal != "" && !digestPattern.MatchString(m.Proposal)) || !digestPattern.MatchString(m.PlanSHA256) {
		return RevisionManifest{}, ErrInvalid
	}
	if _, err := stageLayout(m.Inputs); err != nil {
		return RevisionManifest{}, err
	}
	return m, nil
}
