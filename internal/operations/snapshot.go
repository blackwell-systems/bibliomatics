package operations

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/blackwell-systems/technical-book-toolkit/internal/workspace"
)

// SnapshotLimits bound actual bytes read and copied, not merely stat sizes.
// They are operator settings, not fields of the start request.
type SnapshotLimits struct {
	Files     int
	FileBytes int64
	Bytes     int64
}

type InputFile struct {
	Path   string `json:"path"`
	Bytes  int64  `json:"bytes"`
	SHA256 string `json:"sha256"`
}

type InputManifest struct {
	SchemaVersion int         `json:"schema_version"`
	Files         []InputFile `json:"files"`
	Bytes         int64       `json:"bytes"`
}

func (m InputManifest) Digest() string {
	raw, _ := json.Marshal(m)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

var portableComponent = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

func validInputPath(name string) bool {
	if len(name) == 0 || len(name) > 512 || path.Clean(name) != name {
		return false
	}
	for _, component := range strings.Split(name, "/") {
		if len(component) > 128 || !portableComponent.MatchString(component) || strings.HasSuffix(component, ".") {
			return false
		}
		base := strings.ToUpper(strings.SplitN(component, ".", 2)[0])
		if base == "CON" || base == "PRN" || base == "AUX" || base == "NUL" ||
			(len(base) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) && base[3] >= '0' && base[3] <= '9') {
			return false
		}
	}
	return true
}

func snapshotPaths(paths []string, limits SnapshotLimits) ([]string, error) {
	if limits.Files < 1 || limits.Files > 1024 || limits.FileBytes < 1 || limits.FileBytes > 16<<20 ||
		limits.Bytes < limits.FileBytes || limits.Bytes > 128<<20 || len(paths) == 0 {
		return nil, ErrInvalid
	}
	if len(paths) > limits.Files {
		return nil, ErrCapacity
	}
	names := append([]string(nil), paths...)
	sort.Strings(names)
	// Detect case-fold collisions on both files and directory components.
	seen := map[string]string{}
	leaves := map[string]bool{}
	for _, name := range names {
		if !validInputPath(name) {
			return nil, ErrInvalid
		}
		fold := strings.ToLower(name)
		if leaves[fold] {
			return nil, ErrInvalid
		}
		leaves[fold] = true
		for prefix := name; prefix != "."; prefix = path.Dir(prefix) {
			folded := strings.ToLower(prefix)
			if prior, ok := seen[folded]; ok && prior != prefix {
				return nil, ErrInvalid
			}
			seen[folded] = prefix
		}
	}
	for _, name := range names {
		for prefix := path.Dir(name); prefix != "."; prefix = path.Dir(prefix) {
			if leaves[strings.ToLower(prefix)] {
				return nil, ErrInvalid
			}
		}
	}
	return names, nil
}

type snapshotReader struct {
	ctx context.Context
	r   io.Reader
}

func (r snapshotReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(p)
}

func inputFile(ctx context.Context, root workspace.Root, name string, limit int64, dst io.Writer) (InputFile, error) {
	var row InputFile
	if err := ctx.Err(); err != nil {
		return row, err
	}
	filename, err := root.Resolve("", name)
	if err != nil {
		return row, ErrInvalid
	}
	before, err := os.Lstat(filename)
	if err != nil || !before.Mode().IsRegular() {
		return row, ErrInvalid
	}
	if before.Size() > limit {
		return row, ErrCapacity
	}
	f, err := os.Open(filename)
	if err != nil {
		return row, ErrInvalid
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !opened.Mode().IsRegular() || !os.SameFile(before, opened) {
		return row, ErrStale
	}
	h := sha256.New()
	// Read at most one byte beyond the limit to detect growth. Never write
	// that extra byte to the staged destination.
	reader := snapshotReader{ctx, f}
	n, err := io.Copy(io.MultiWriter(dst, h), io.LimitReader(reader, limit))
	if err != nil {
		return row, err
	}
	var extra [1]byte
	if count, err := io.ReadFull(reader, extra[:]); count != 0 {
		return row, ErrCapacity
	} else if err != io.EOF {
		return row, err
	}
	after, err := os.Lstat(filename)
	if err != nil || !os.SameFile(before, after) || n != before.Size() || after.Size() != n || !before.ModTime().Equal(after.ModTime()) {
		return row, ErrStale
	}
	return InputFile{Path: name, Bytes: n, SHA256: hex.EncodeToString(h.Sum(nil))}, ctx.Err()
}

func collectInputs(ctx context.Context, root workspace.Root, names []string, limits SnapshotLimits, stage string) (InputManifest, error) {
	m := InputManifest{SchemaVersion: 1, Files: make([]InputFile, 0, len(names))}
	for _, name := range names {
		limit := min(limits.FileBytes, limits.Bytes-m.Bytes)
		var row InputFile
		var err error
		if stage == "" {
			row, err = inputFile(ctx, root, name, limit, io.Discard)
		} else {
			filename := filepath.Join(stage, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(filename), 0700); err != nil {
				return InputManifest{}, err
			}
			f, err := os.OpenFile(filename, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
			if err != nil {
				return InputManifest{}, err
			}
			row, err = inputFile(ctx, root, name, limit, f)
			closeErr := f.Close()
			if err == nil {
				err = closeErr
			}
			if err != nil {
				return InputManifest{}, err
			}
		}
		if err != nil {
			return InputManifest{}, err
		}
		m.Bytes += row.Bytes
		m.Files = append(m.Files, row)
	}
	return m, ctx.Err()
}

// CaptureInputs fingerprints a fixed operator allowlist of regular files.
// Directory recursion, glob expansion, symlinks and special files are excluded.
// The trusted source must not be subject to hostile concurrent mutation.
func CaptureInputs(ctx context.Context, root workspace.Root, paths []string, limits SnapshotLimits) (InputManifest, error) {
	names, err := snapshotPaths(paths, limits)
	if err != nil {
		return InputManifest{}, err
	}
	if root == "" || !filepath.IsAbs(string(root)) {
		return InputManifest{}, ErrInvalid
	}
	return collectInputs(ctx, root, names, limits, "")
}

// stageInputs is an internal preparation primitive, not a job-start API.
// A future manager must authorize the job before invoking it. It creates a
// private fresh directory outside the source tree, checks the admitted digest
// before copying, and independently rechecks both the source and copied bytes.
// It returns no runnable command, and does not start a process.
func stageInputs(ctx context.Context, root workspace.Root, parent workspace.Root, paths []string, limits SnapshotLimits, expected string) (_ string, err error) {
	if !digestPattern.MatchString(expected) || root == "" || parent == "" || !filepath.IsAbs(string(root)) || !filepath.IsAbs(string(parent)) {
		return "", ErrInvalid
	}
	if _, err := root.Relative(string(parent)); err == nil {
		return "", ErrInvalid
	}
	names, err := snapshotPaths(paths, limits)
	if err != nil {
		return "", err
	}
	first, err := collectInputs(ctx, root, names, limits, "")
	if err != nil {
		return "", err
	}
	if first.Digest() != expected {
		return "", ErrStale
	}
	stage, err := os.MkdirTemp(string(parent), "booktool-input-")
	if err != nil {
		return "", err
	}
	success := false
	defer func() {
		if !success {
			if cleanupErr := os.RemoveAll(stage); cleanupErr != nil {
				err = errors.Join(err, ErrQuarantined)
			}
		}
	}()
	copied, err := collectInputs(ctx, root, names, limits, stage)
	if err != nil {
		return "", err
	}
	if copied.Digest() != expected {
		return "", ErrStale
	}
	stagedRoot, err := workspace.Open(stage)
	if err != nil {
		return "", err
	}
	for _, candidate := range []workspace.Root{stagedRoot, root} {
		m, err := collectInputs(ctx, candidate, names, limits, "")
		if err != nil {
			return "", err
		}
		if m.Digest() != expected {
			return "", ErrStale
		}
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	success = true
	return stage, nil
}
