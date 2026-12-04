//go:build linux

package authoring

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const archiveMagic = "BIBREV01"
const maxArchiveManifest = 4 << 20
const maxArchiveBytes = MaxStageBytes + maxArchiveManifest + 4*MaxStageEntries + 12

// ContentStore retains private baseline and candidate input archives by manifest digest.
// It grants no authority to advance a ledger, extract into a checkout,
// execute a verification plan, approve or publish content.
type ContentStore struct {
	dir         string
	publication string
	edition     string
}

type ContentInstall struct {
	Digest string `json:"revision_sha256"`
	Replay bool   `json:"replay"`
}

func OpenContentStore(dir, publication, edition string) (*ContentStore, error) {
	if !filepath.IsAbs(dir) || !digestPattern.MatchString(publication) || !segmentPattern.MatchString(edition) {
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
	return &ContentStore{dir: resolved, publication: publication, edition: edition}, nil
}

func archiveNames(m RevisionManifest) []string {
	names := []string{}
	for name, value := range m.Inputs {
		if digestPattern.MatchString(value) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

func archiveWrite(w io.Writer, data []byte) error {
	if err := binary.Write(w, binary.BigEndian, uint32(len(data))); err != nil {
		return err
	}
	n, err := w.Write(data)
	if err == nil && n != len(data) {
		return io.ErrShortWrite
	}
	return err
}

func archiveRead(r io.Reader, limit int) ([]byte, error) {
	var size uint32
	if err := binary.Read(r, binary.BigEndian, &size); err != nil {
		return nil, err
	}
	if uint64(size) > uint64(limit) {
		return nil, ErrLimit
	}
	raw := make([]byte, int(size))
	_, err := io.ReadFull(r, raw)
	return raw, err
}

func (s *ContentStore) archivePath(digest string) (string, error) {
	if s == nil || !digestPattern.MatchString(digest) {
		return "", ErrInvalid
	}
	return filepath.Join(s.dir, digest+".rev"), nil
}

// readArchive validates the complete archive before exposing any result.
// The length-prefixed format carries no executable modes or path headers:
// the canonical manifest alone defines names and ordering.
func (s *ContentStore) readArchive(ctx context.Context, name, digest string, collect bool) (RevisionManifest, map[string][]byte, error) {
	fail := func(err error) (RevisionManifest, map[string][]byte, error) {
		return RevisionManifest{}, nil, err
	}
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	info, err := os.Lstat(name)
	if err != nil {
		return fail(err)
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() > maxArchiveBytes {
		return fail(ErrInvalid)
	}
	f, err := os.Open(name)
	if err != nil {
		return fail(err)
	}
	defer f.Close()
	magic := make([]byte, len(archiveMagic))
	if _, err := io.ReadFull(f, magic); err != nil || string(magic) != archiveMagic {
		return fail(ErrRevisionCorrupt)
	}
	raw, err := archiveRead(f, maxArchiveManifest)
	if err != nil {
		return fail(err)
	}
	m, err := decodeRevisionManifest(raw, digest)
	if err != nil {
		return fail(err)
	}
	if m.Publication != s.publication || m.Edition != s.edition {
		return fail(ErrDenied)
	}
	var inputs map[string][]byte
	if collect {
		inputs = map[string][]byte{}
	}
	total := 0
	for _, name := range archiveNames(m) {
		if err := ctx.Err(); err != nil {
			return fail(err)
		}
		b, err := archiveRead(f, min(MaxStageFile, MaxStageBytes-total))
		if err != nil {
			return fail(err)
		}
		if hash(b) != m.Inputs[name] {
			return fail(ErrRevisionCorrupt)
		}
		total += len(b)
		if collect {
			inputs[name] = b
		}
	}
	var tail [1]byte
	if n, err := f.Read(tail[:]); n != 0 || err != io.EOF {
		return fail(ErrRevisionCorrupt)
	}
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	return m, inputs, nil
}

func (s *ContentStore) Verify(ctx context.Context, digest string) (RevisionManifest, error) {
	name, err := s.archivePath(digest)
	if err != nil {
		return RevisionManifest{}, err
	}
	m, _, err := s.readArchive(ctx, name, digest, false)
	return m, err
}

// ReadInputs returns a bounded in-memory snapshot only after all archive
// bytes have been verified. Directories and absent optionals are in the
// manifest, not the regular-file byte map. No extraction is performed.
func (s *ContentStore) ReadInputs(ctx context.Context, digest string) (RevisionManifest, map[string][]byte, error) {
	name, err := s.archivePath(digest)
	if err != nil {
		return RevisionManifest{}, nil, err
	}
	return s.readArchive(ctx, name, digest, true)
}

func separateTrees(a, b string) bool {
	inside := func(parent, child string) bool {
		rel, err := filepath.Rel(parent, child)
		return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
	}
	return !inside(a, b) && !inside(b, a)
}

// Install commits one verified baseline or candidate content archive. The stage is reverified
// before publication of the archive; this is not a publication revision
// commit. Failed sync after link is ambiguous, so retry the exact digest.
func (s *ContentStore) Install(ctx context.Context, stage Stage) (ContentInstall, error) {
	target, err := s.archivePath(stage.Digest)
	if err != nil {
		return ContentInstall{}, err
	}
	if err := ctx.Err(); err != nil {
		return ContentInstall{}, err
	}
	resolved, err := filepath.EvalSymlinks(stage.Directory)
	if err != nil {
		return ContentInstall{}, err
	}
	if resolved != stage.Directory || !separateTrees(s.dir, resolved) {
		return ContentInstall{}, ErrDenied
	}
	m, err := verifyStage(ctx, stage)
	if err != nil {
		return ContentInstall{}, err
	}
	if m.Publication != s.publication || m.Edition != s.edition {
		return ContentInstall{}, ErrDenied
	}
	replay := func() (ContentInstall, error) {
		if _, err := s.Verify(ctx, stage.Digest); err != nil {
			return ContentInstall{}, err
		}
		if err := revisionDirSync(s.dir); err != nil {
			return ContentInstall{}, err
		}
		return ContentInstall{Digest: stage.Digest, Replay: true}, nil
	}
	if _, err := os.Lstat(target); err == nil {
		return replay()
	} else if !os.IsNotExist(err) {
		return ContentInstall{}, err
	}
	raw, err := json.Marshal(m)
	if err != nil || len(raw) > maxArchiveManifest || hash(raw) != stage.Digest {
		return ContentInstall{}, ErrInvalid
	}
	f, err := os.CreateTemp(s.dir, ".content-")
	if err != nil {
		return ContentInstall{}, err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if _, err := io.WriteString(f, archiveMagic); err != nil {
		return ContentInstall{}, err
	}
	if err := archiveWrite(f, raw); err != nil {
		return ContentInstall{}, err
	}
	total := 0
	for _, name := range archiveNames(m) {
		if err := ctx.Err(); err != nil {
			return ContentInstall{}, err
		}
		b, err := readStageFile(filepath.Join(resolved, "workspace", filepath.FromSlash(name)), int64(min(MaxStageFile, MaxStageBytes-total)))
		if err != nil {
			return ContentInstall{}, err
		}
		if hash(b) != m.Inputs[name] {
			return ContentInstall{}, ErrStale
		}
		total += len(b)
		if err := archiveWrite(f, b); err != nil {
			return ContentInstall{}, err
		}
	}
	if err := f.Sync(); err != nil {
		return ContentInstall{}, err
	}
	if err := f.Close(); err != nil {
		return ContentInstall{}, err
	}
	if _, _, err := s.readArchive(ctx, f.Name(), stage.Digest, false); err != nil {
		return ContentInstall{}, err
	}
	if _, err := verifyStage(ctx, stage); err != nil {
		return ContentInstall{}, err
	}
	if err := ctx.Err(); err != nil {
		return ContentInstall{}, err
	}
	if err := os.Link(f.Name(), target); err != nil {
		if errors.Is(err, os.ErrExist) {
			return replay()
		}
		return ContentInstall{}, err
	}
	if err := revisionDirSync(s.dir); err != nil {
		return ContentInstall{}, err
	}
	return ContentInstall{Digest: stage.Digest}, nil
}
