package asciidoc

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime/debug"
	"sort"
	"strings"
	"time"

	"github.com/blackwell-systems/bibliomatics/internal/document"
	"github.com/blackwell-systems/bibliomatics/internal/workspace"
)

// SnapshotPolicy selects what happens when no stored snapshot can be proven
// current. It has no default: callers must choose one explicitly.
type SnapshotPolicy string

const (
	// ParseOnMiss reuses a proven snapshot, otherwise parses and stores a new one.
	ParseOnMiss SnapshotPolicy = "parse-on-miss"
	// RequireStored reuses a proven snapshot and fails rather than parsing.
	RequireStored SnapshotPolicy = "require"
)

// SnapshotFormat versions the stored record layout and its binding fields.
const SnapshotFormat = "bibliomatics-parse-snapshot-v1"

const (
	absentInput        = "absent"
	maxSnapshotRecord  = 64 << 20
	snapshotRecordExt  = ".snapshot"
	snapshotMtimeSlack = 2 * time.Second
)

// timeDependent matches references to Asciidoctor's intrinsic date and time
// attributes, such as {localdate} or {docyear}. Their values follow the clock
// or the entry's modification time rather than consumed bytes, so a document
// that references them is never stored. Asciidoctor matches attribute
// reference names case-insensitively. A conditional such as
// ifdef::localdate[] is constant (always defined) and does not match.
var timeDependent = regexp.MustCompile(`(?i)\{(local|doc)(date|time|datetime|year)\}`)

var imageID = regexp.MustCompile(`^sha256:[a-f0-9]{64}$`)

// SnapshotKey is everything except consumed file contents that determines the
// parser's output. Distinct keys never share a stored record.
type SnapshotKey struct {
	Format         string   `json:"format"`
	Root           string   `json:"root"`
	Entry          string   `json:"entry"`
	Attributes     []string `json:"attributes"`
	ImageID        string   `json:"image_id"`
	Extractor      string   `json:"extractor_sha256"`
	DocumentSchema int      `json:"document_schema"`
	Toolkit        string   `json:"toolkit"`
}

// snapshotRecord is the first line of a stored record. The raw parser
// output follows the newline unchanged.
type snapshotRecord struct {
	Key            SnapshotKey       `json:"key"`
	Inputs         map[string]string `json:"inputs"`
	SnapshotSHA256 string            `json:"snapshot_sha256"`
	SnapshotBytes  int               `json:"snapshot_bytes"`
}

// SnapshotUse records which snapshot a command used, for reports and receipts.
type SnapshotUse struct {
	Entry          string `json:"entry"`
	Source         string `json:"source"`
	Key            string `json:"key,omitempty"`
	ImageID        string `json:"image_id,omitempty"`
	BindingSHA256  string `json:"binding_sha256,omitempty"`
	SnapshotSHA256 string `json:"snapshot_sha256,omitempty"`
	Stored         bool   `json:"stored"`
	Reason         string `json:"reason,omitempty"`
}

// Snapshot sources.
const (
	SourceReused      = "reused"
	SourceParsed      = "parsed"
	SourceUnavailable = "unavailable"
)

// SnapshotCache stores raw parser output bound to its exact effective inputs.
// The directory is a trusted local store, like render-cache: records are
// integrity-checked against current files, not authenticated.
type SnapshotCache struct {
	dir       string
	policy    SnapshotPolicy
	toolkit   string
	extractor string
	inspect   func(ctx context.Context, image string) (string, error)
	run       func(ctx context.Context, root workspace.Root, entry, image string, attributes []string) ([]byte, error)
	now       func() time.Time
}

// NewSnapshotCache opens or creates dir and validates the explicit policy.
func NewSnapshotCache(dir string, policy SnapshotPolicy) (*SnapshotCache, error) {
	if policy != ParseOnMiss && policy != RequireStored {
		return nil, fmt.Errorf("snapshot policy must be %q or %q", ParseOnMiss, RequireStored)
	}
	if dir == "" {
		return nil, fmt.Errorf("snapshot cache directory required")
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	if err = os.MkdirAll(abs, 0700); err != nil {
		return nil, fmt.Errorf("snapshot cache: %w", err)
	}
	info, err := os.Lstat(abs)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("snapshot cache is not a directory: %s", dir)
	}
	return &SnapshotCache{dir: abs, policy: policy, toolkit: toolkitIdentity(), extractor: ExtractorSHA256(),
		inspect: localImageID, run: parseRaw, now: time.Now}, nil
}

// toolkitIdentity names the running build. A rebuilt toolkit with different
// source never reuses a snapshot stored by another build.
func toolkitIdentity() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "unknown"
	}
	id := info.Main.Path + "@" + info.Main.Version
	for _, s := range info.Settings {
		if s.Key == "vcs.revision" || s.Key == "vcs.modified" {
			id += " " + s.Key + "=" + s.Value
		}
	}
	return id
}

// localImageID resolves a local image reference to its content-addressed ID.
func localImageID(ctx context.Context, image string) (string, error) {
	if image == "" || strings.HasPrefix(image, "-") || strings.TrimSpace(image) != image {
		return "", fmt.Errorf("invalid local parser image")
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "docker", "image", "inspect", "--format", "{{.Id}}", image)
	cmd.WaitDelay = 2 * time.Second
	out := boundedOutput{limit: 4096, cancel: cancel}
	cmd.Stdout, cmd.Stderr = &out, io.Discard
	if err := cmd.Run(); err != nil || out.overflow {
		return "", fmt.Errorf("parser image identity unavailable: %s", image)
	}
	id := strings.TrimSpace(out.buffer.String())
	if !imageID.MatchString(id) {
		return "", fmt.Errorf("parser image identity unavailable: %s", image)
	}
	return id, nil
}

// Parse returns a snapshot for entry: a stored one when every bound input is
// unchanged, otherwise a fresh parse (ParseOnMiss) or an error (RequireStored).
// The returned use is meaningful even on error.
func (c *SnapshotCache) Parse(ctx context.Context, rootName, entry, image string, attributes []string) (document.Document, SnapshotUse, error) {
	use := SnapshotUse{Entry: entry, Source: SourceUnavailable}
	root, entry, err := resolveEntry(rootName, entry)
	if err != nil {
		return document.Document{}, use, err
	}
	use.Entry = entry
	id, err := c.inspect(ctx, image)
	if err != nil {
		use.Reason = err.Error()
		return document.Document{}, use, err
	}
	use.ImageID = id
	key := SnapshotKey{Format: SnapshotFormat, Root: string(root), Entry: entry, Attributes: append([]string{}, attributes...),
		ImageID: id, Extractor: c.extractor, DocumentSchema: 1, Toolkit: c.toolkit}
	if key.Attributes == nil {
		key.Attributes = []string{}
	}
	name, err := keyName(key)
	if err != nil {
		return document.Document{}, use, err
	}
	use.Key = name
	record := filepath.Join(c.dir, name+snapshotRecordExt)
	d, binding, snapshotSHA, reason := c.lookup(root, key, record)
	if reason == "" {
		use.Source, use.Stored, use.BindingSHA256, use.SnapshotSHA256 = SourceReused, true, binding, snapshotSHA
		return d, use, nil
	}
	if c.policy == RequireStored {
		use.Reason = reason
		return document.Document{}, use, fmt.Errorf("no reusable parse snapshot (%s)", reason)
	}
	started := c.now()
	raw, err := c.run(ctx, root, entry, id, attributes)
	if err != nil {
		use.Reason = reason
		return document.Document{}, use, err
	}
	d, err = decodeSnapshot(raw, entry)
	if err != nil {
		use.Reason = reason
		return document.Document{}, use, err
	}
	sum := sha256.Sum256(raw)
	use.Source, use.SnapshotSHA256 = SourceParsed, hex.EncodeToString(sum[:])
	binding, err = c.store(root, key, record, d, raw, started)
	if err != nil {
		// The fresh snapshot is still valid; only reuse is lost.
		use.Reason = reason + "; not stored: " + err.Error()
		return d, use, nil
	}
	use.Stored, use.BindingSHA256, use.Reason = true, binding, reason
	return d, use, nil
}

func keyName(key SnapshotKey) (string, error) {
	b, err := json.Marshal(key)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}

// lookup returns a stored snapshot only when its record matches the key, its
// bytes match the recorded digest, the inputs derived from the snapshot itself
// match the recorded set, and every input is unchanged on disk. Otherwise it
// returns the reason the record cannot be used.
func (c *SnapshotCache) lookup(root workspace.Root, key SnapshotKey, path string) (document.Document, string, string, string) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return document.Document{}, "", "", "no stored snapshot"
	}
	if err != nil || !info.Mode().IsRegular() {
		return document.Document{}, "", "", "stored snapshot is not a regular file"
	}
	f, err := os.Open(path)
	if err != nil {
		return document.Document{}, "", "", "stored snapshot unreadable"
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxSnapshotRecord+document.MaxSnapshotBytes+2))
	if err != nil || len(data) > maxSnapshotRecord+document.MaxSnapshotBytes+1 {
		return document.Document{}, "", "", "stored snapshot unreadable or oversized"
	}
	head, raw, ok := bytes.Cut(data, []byte{'\n'})
	if !ok || len(head) > maxSnapshotRecord {
		return document.Document{}, "", "", "stored snapshot record damaged"
	}
	var rec snapshotRecord
	dec := json.NewDecoder(bytes.NewReader(head))
	dec.DisallowUnknownFields()
	if dec.Decode(&rec) != nil || dec.Decode(new(any)) != io.EOF || rec.Inputs == nil {
		return document.Document{}, "", "", "stored snapshot record damaged"
	}
	if !reflect.DeepEqual(rec.Key, key) {
		return document.Document{}, "", "", "stored snapshot belongs to a different root, entry, attribute list, parser or toolkit"
	}
	sum := sha256.Sum256(raw)
	snapshotSHA := hex.EncodeToString(sum[:])
	if rec.SnapshotBytes != len(raw) || rec.SnapshotSHA256 != snapshotSHA {
		return document.Document{}, "", "", "stored snapshot bytes damaged"
	}
	d, err := decodeSnapshot(raw, key.Entry)
	if err != nil {
		return document.Document{}, "", "", "stored snapshot invalid: " + err.Error()
	}
	expected, err := snapshotInputs(d)
	if err != nil {
		return document.Document{}, "", "", "stored snapshot inputs invalid: " + err.Error()
	}
	if len(expected) != len(rec.Inputs) {
		return document.Document{}, "", "", "stored input list does not match the snapshot"
	}
	names := make([]string, 0, len(expected))
	for name, kind := range expected {
		recorded, ok := rec.Inputs[name]
		if !ok || (kind == inputPresent && recorded == absentInput) || (kind == inputAbsent && recorded != absentInput) {
			return document.Document{}, "", "", "stored input list does not match the snapshot"
		}
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		state, _, err := inputState(root, name, false)
		if err != nil {
			return document.Document{}, "", "", "input " + name + " cannot be checked: " + err.Error()
		}
		if state != rec.Inputs[name] {
			if state == absentInput {
				return document.Document{}, "", "", "input " + name + " was removed"
			}
			if rec.Inputs[name] == absentInput {
				return document.Document{}, "", "", "input " + name + " now exists"
			}
			return document.Document{}, "", "", "input " + name + " changed"
		}
	}
	binding := sha256.Sum256(head)
	return d, hex.EncodeToString(binding[:]), snapshotSHA, ""
}

type inputKind int

const (
	inputPresent  inputKind = iota // consumed by the parser; must exist
	inputAbsent                    // looked up by the parser and missing; must stay missing
	inputObserved                  // image the converter may read; either state is bound
)

// snapshotInputs derives every file the parse depended on from the snapshot:
// the entry, consumed includes, include targets that were missing and local
// image targets. The stored list must equal this set exactly.
func snapshotInputs(d document.Document) (map[string]inputKind, error) {
	inputs := map[string]inputKind{}
	set := func(p string, kind inputKind) error {
		if p == "" || path.IsAbs(p) || p != path.Clean(p) || p == ".." || strings.HasPrefix(p, "../") {
			return fmt.Errorf("unsafe input path %q", p)
		}
		prev, ok := inputs[p]
		switch {
		case !ok || prev == kind:
			inputs[p] = kind
		case kind == inputObserved:
		case prev == inputObserved:
			inputs[p] = kind
		default:
			return fmt.Errorf("input %s both consumed and missing", p)
		}
		return nil
	}
	if err := set(d.Entry, inputPresent); err != nil {
		return nil, err
	}
	for _, p := range d.Includes {
		if err := set(p, inputPresent); err != nil {
			return nil, err
		}
	}
	for _, p := range d.MissingOptional {
		if err := set(p, inputAbsent); err != nil {
			return nil, err
		}
	}
	for _, e := range d.IncludeEvents {
		kind := inputAbsent
		if e.State == "present" {
			kind = inputPresent
		}
		if err := set(e.Path, kind); err != nil {
			return nil, err
		}
	}
	image := func(target, imagesdir string) error {
		if p, ok := document.AssetPath(d.Entry, imagesdir, target); ok {
			return set(p, inputObserved)
		}
		return nil
	}
	for _, n := range d.Nodes {
		if n.Kind == "image" {
			target, _ := n.Attributes["target"].(string)
			dir, _ := n.Attributes["imagesdir"].(string)
			if err := image(target, dir); err != nil {
				return nil, err
			}
		}
	}
	for _, e := range d.Inline {
		if e.Kind == "image" {
			dir, _ := e.Attributes["imagesdir"].(string)
			if err := image(e.Target, dir); err != nil {
				return nil, err
			}
		}
	}
	return inputs, nil
}

// inputState returns the file's SHA-256 or absentInput. With scan set it
// also reports whether the bytes mention a time-dependent attribute.
func inputState(root workspace.Root, name string, scan bool) (string, bool, error) {
	p, err := root.Resolve("", name)
	if err != nil {
		return "", false, err
	}
	info, err := os.Lstat(p)
	if errors.Is(err, os.ErrNotExist) {
		return absentInput, false, nil
	}
	if err != nil {
		return "", false, err
	}
	if !info.Mode().IsRegular() {
		return "", false, fmt.Errorf("not a regular file")
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return "", false, err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), scan && timeDependent.Match(b), nil
}

// store binds a fresh snapshot to the current inputs and publishes it with an
// atomic rename. It refuses when the binding cannot be established: inputs
// that changed state, were modified during or just before the parse, or
// mention time-dependent attributes.
func (c *SnapshotCache) store(root workspace.Root, key SnapshotKey, path string, d document.Document, raw []byte, started time.Time) (string, error) {
	for _, a := range key.Attributes {
		if timeDependent.MatchString(a) {
			return "", fmt.Errorf("attributes mention a time-dependent attribute")
		}
	}
	expected, err := snapshotInputs(d)
	if err != nil {
		return "", err
	}
	inputs := make(map[string]string, len(expected))
	for name, kind := range expected {
		state, dated, err := inputState(root, name, true)
		if err != nil {
			return "", fmt.Errorf("input %s: %w", name, err)
		}
		if (kind == inputPresent && state == absentInput) || (kind == inputAbsent && state != absentInput) {
			return "", fmt.Errorf("input %s changed during the parse", name)
		}
		if dated {
			return "", fmt.Errorf("input %s mentions a time-dependent attribute", name)
		}
		if state != absentInput {
			p, _ := root.Resolve("", name)
			if info, err := os.Stat(p); err != nil || !info.ModTime().Before(started.Add(-snapshotMtimeSlack)) {
				return "", fmt.Errorf("input %s was modified during or just before the parse", name)
			}
		}
		inputs[name] = state
	}
	sum := sha256.Sum256(raw)
	head, err := json.Marshal(snapshotRecord{Key: key, Inputs: inputs, SnapshotSHA256: hex.EncodeToString(sum[:]), SnapshotBytes: len(raw)})
	if err != nil {
		return "", err
	}
	if len(head) > maxSnapshotRecord {
		return "", fmt.Errorf("input list exceeds the record limit")
	}
	tmp, err := os.CreateTemp(c.dir, ".tmp-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(append(append(head, '\n'), raw...))
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return "", err
	}
	if err = os.Rename(tmp.Name(), path); err != nil {
		return "", err
	}
	binding := sha256.Sum256(head)
	return hex.EncodeToString(binding[:]), nil
}
