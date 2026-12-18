// Package receipt stores verification results under a content-addressed
// key, so a check whose inputs, parameters and tools are unchanged reuses
// its earlier result instead of running again (#54). A result is never
// reused across a change of any input digest, parameter, the running
// bibliomatics executable or the external programs the check runs.
package receipt

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
)

// SchemaVersion is the receipt format; a new format never reads an old one.
const SchemaVersion = 1

// Key identifies one check run. Its digest names the receipt.
type Key struct {
	Schema int    `json:"schema"`
	Check  string `json:"check"`
	// Tool is the SHA-256 of the running bibliomatics executable.
	Tool string `json:"tool"`
	// Programs maps each external program the check runs to its version
	// output.
	Programs map[string]string `json:"programs"`
	// Inputs maps each input file's role (reference, candidate, input) to
	// its SHA-256.
	Inputs map[string]string `json:"inputs"`
	// Params is every parameter of the check after defaults, as JSON.
	Params json.RawMessage `json:"params"`
}

// Digest is the SHA-256 of the key's canonical JSON (maps sorted by key).
func (k Key) Digest() (string, error) {
	b, err := canonical(k)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}

func canonical(v any) ([]byte, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	// Round-trip through a generic value so nested parameter objects are
	// also written with sorted keys.
	var g any
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	if err := d.Decode(&g); err != nil {
		return nil, err
	}
	return json.Marshal(g)
}

// NewKey builds a key: params is marshaled as is, every input file is
// hashed, and each program's version is read once per process.
func NewKey(check string, params any, inputs map[string]string, programs ...[]string) (Key, error) {
	k := Key{Schema: SchemaVersion, Check: check, Inputs: map[string]string{}, Programs: map[string]string{}}
	var err error
	if k.Tool, err = executableDigest(); err != nil {
		return k, err
	}
	if k.Params, err = json.Marshal(params); err != nil {
		return k, err
	}
	for role, path := range inputs {
		if k.Inputs[role], err = FileDigest(path); err != nil {
			return k, err
		}
	}
	for _, p := range programs {
		if len(p) == 0 {
			continue
		}
		k.Programs[p[0]] = programVersion(p...)
	}
	return k, nil
}

// FileDigest is the SHA-256 of a file's contents.
func FileDigest(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

var (
	exeOnce   sync.Once
	exeDigest string
	exeErr    error
	progMu    sync.Mutex
	progCache = map[string]string{}
)

// executableDigest hashes the running executable, so any rebuild, even of
// a modified tree, has its own receipts.
func executableDigest() (string, error) {
	exeOnce.Do(func() {
		var path string
		if path, exeErr = os.Executable(); exeErr == nil {
			exeDigest, exeErr = FileDigest(path)
		}
	})
	return exeDigest, exeErr
}

// programVersion runs a version command (for example pdftoppm -v) and
// returns its trimmed output; a program that cannot run is recorded as
// such, which keys its receipts apart from a working one.
func programVersion(cmd ...string) string {
	id := strings.Join(cmd, " ")
	progMu.Lock()
	defer progMu.Unlock()
	if v, ok := progCache[id]; ok {
		return v
	}
	out, err := exec.Command(cmd[0], cmd[1:]...).CombinedOutput()
	v := strings.TrimSpace(string(out))
	if err != nil && v == "" {
		v = "unavailable: " + err.Error()
	}
	progCache[id] = v
	return v
}

// Store is a directory of receipts.
type Store struct{ dir string }

// Open returns the store in dir, creating it.
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return &Store{dir: dir}, nil
}

type file struct {
	Key          Key             `json:"key"`
	Result       json.RawMessage `json:"result"`
	ResultSHA256 string          `json:"result_sha256"`
}

func (s *Store) path(digest string) string { return filepath.Join(s.dir, digest+".json") }

// ErrCorrupt reports a receipt whose key or result digest does not match;
// it is treated as a miss.
var ErrCorrupt = errors.New("receipt does not match its key or digest")

// Load decodes the stored result of key into v. It returns false (and no
// error) when there is no receipt, and false with ErrCorrupt when the
// receipt exists but its key or result digest does not verify.
func (s *Store) Load(k Key, v any) (bool, error) {
	digest, err := k.Digest()
	if err != nil {
		return false, err
	}
	b, err := os.ReadFile(s.path(digest))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var f file
	if err := json.Unmarshal(b, &f); err != nil {
		return false, fmt.Errorf("%w: %v", ErrCorrupt, err)
	}
	stored, err := f.Key.Digest()
	if err != nil || stored != digest {
		return false, ErrCorrupt
	}
	sum := sha256.Sum256(f.Result)
	if hex.EncodeToString(sum[:]) != f.ResultSHA256 {
		return false, ErrCorrupt
	}
	if err := json.Unmarshal(f.Result, v); err != nil {
		return false, fmt.Errorf("%w: %v", ErrCorrupt, err)
	}
	return true, nil
}

// Save stores v as the result of key, atomically.
func (s *Store) Save(k Key, v any) error {
	digest, err := k.Digest()
	if err != nil {
		return err
	}
	result, err := json.Marshal(v)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(result)
	// Compact, so the stored result bytes are exactly the hashed ones.
	b, err := json.Marshal(file{Key: k, Result: result, ResultSHA256: hex.EncodeToString(sum[:])})
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(s.dir, ".receipt-*")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(append(b, '\n')); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return os.Rename(tmp.Name(), s.path(digest))
}
