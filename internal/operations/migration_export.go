package operations

import (
	"bytes"
	"encoding/json"
	"os"
	"sort"
	"strings"
)

// migrationExport is a bounded, private in-memory snapshot. It contains
// idempotency keys and evidence; never expose it to an untrusted transport.
// A validated export is not a cutover authorization or an import operation.
type migrationExport struct {
	manifest []byte
	state    []byte
	results  map[string][]byte
}

type migrationManifest struct {
	SchemaVersion int                       `json:"schema_version"`
	Source        string                    `json:"source"`
	ConfigSHA256  string                    `json:"config_sha256"`
	Revision      uint64                    `json:"revision"`
	StateBytes    int                       `json:"state_bytes"`
	StateSHA256   string                    `json:"state_sha256"`
	Results       []migrationArtifactRecord `json:"results"`
}

type migrationArtifactRecord struct {
	JobID  string `json:"job_id"`
	Bytes  int    `json:"bytes"`
	SHA256 string `json:"sha256"`
}

const maxMigrationManifestBytes = 1 << 20

// exportQuiescent is called on an already owned store; opening a store
// solely for export must not trigger automatic interruption/recovery.
// No state transition, staging cleanup, or source deletion occurs here.
func (s *durableStore) exportQuiescent() (migrationExport, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.exportQuiescentLocked()
}

func (s *durableStore) exportQuiescentLocked() (migrationExport, error) {
	if err := s.ready(); err != nil {
		return migrationExport{}, err
	}
	if s.leases != 0 || s.recovery || s.ledger.quarantined || s.ledger.queued != 0 || s.ledger.running != 0 {
		return migrationExport{}, ErrConflict
	}
	// This initial export supports only the accepted filesystem format.
	// Any unknown directory entry (including scratch/staging) blocks it.
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return migrationExport{}, err
	}
	for _, e := range entries {
		name := e.Name()
		if name == "owner.lock" || name == "state.json" {
			continue
		}
		id := strings.TrimSuffix(strings.TrimPrefix(name, "result-"), ".json")
		if !jobIDPattern.MatchString(id) || name != resultFilename(id) {
			return migrationExport{}, ErrQuarantined
		}
	}
	raw, err := s.stateIO.load()
	if err != nil {
		return migrationExport{}, err
	}
	id, err := identifyGeneration(raw)
	if err != nil || id != s.generation {
		return migrationExport{}, ErrQuarantined
	}
	if _, err := s.inspectArtifacts(false); err != nil {
		return migrationExport{}, err
	}
	manifest := migrationManifest{SchemaVersion: 1, Source: "filesystem-v1", ConfigSHA256: id.config,
		Revision: id.revision, StateBytes: len(raw), StateSHA256: id.digest,
		Results: []migrationArtifactRecord{}}
	out := migrationExport{state: raw, results: map[string][]byte{}}
	for _, j := range s.ledger.jobs {
		if !j.State.Terminal() || j.State == Interrupted {
			return migrationExport{}, ErrConflict
		}
		if j.State != Succeeded {
			continue
		}
		result, err := s.artifactIO.read(j.ID)
		if err != nil || bytesDigest(result) != j.EvidenceSHA256 {
			return migrationExport{}, ErrQuarantined
		}
		out.results[j.ID] = result
		manifest.Results = append(manifest.Results, migrationArtifactRecord{JobID: j.ID, Bytes: len(result), SHA256: bytesDigest(result)})
	}
	sort.Slice(manifest.Results, func(i, j int) bool { return manifest.Results[i].JobID < manifest.Results[j].JobID })
	out.manifest, err = json.Marshal(manifest)
	if err != nil {
		return migrationExport{}, err
	}
	if err := validateMigrationExport(s.cfg, out); err != nil {
		return migrationExport{}, err
	}
	return out, nil
}

// validateMigrationExport validates both the manifest and the core's
// authoritative state/artifact relationships. It is not a signature or
// proof of source ownership. The caller must retain trusted custody.
func validateMigrationExport(cfg Config, in migrationExport) error {
	var m migrationManifest
	if len(in.manifest) == 0 || len(in.manifest) > maxMigrationManifestBytes ||
		json.Unmarshal(in.manifest, &m) != nil || m.SchemaVersion != 1 ||
		m.Source != "filesystem-v1" || m.Results == nil ||
		len(m.Results) > maxDurableJobs || len(in.results) != len(m.Results) {
		return ErrInvalid
	}
	canonical, err := json.Marshal(m)
	if err != nil || !bytes.Equal(canonical, in.manifest) {
		return ErrInvalid
	}
	if len(in.state) == 0 || len(in.state) > maxStateBytes || m.StateBytes != len(in.state) ||
		m.StateSHA256 != bytesDigest(in.state) || m.ConfigSHA256 != configIdentity(cfg) {
		return ErrInvalid
	}
	state, err := decodeState(in.state)
	if err != nil || state.Revision != m.Revision || state.ConfigSHA256 != m.ConfigSHA256 || state.Quarantined {
		return ErrInvalid
	}
	ledger, err := restoreLedger(cfg, state)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	last := ""
	var total int64
	for _, r := range m.Results {
		if !jobIDPattern.MatchString(r.JobID) || r.JobID <= last || r.Bytes <= 0 || r.Bytes > maxResultBytes {
			return ErrInvalid
		}
		last = r.JobID
		raw, ok := in.results[r.JobID]
		if !ok || len(raw) != r.Bytes || bytesDigest(raw) != r.SHA256 {
			return ErrInvalid
		}
		total += int64(len(raw))
		if total > maxStoredResultBytes {
			return ErrCapacity
		}
		j, err := ledger.Status(r.JobID)
		if err != nil || j.State != Succeeded || j.EvidenceSHA256 != r.SHA256 {
			return ErrInvalid
		}
		if _, err := decodeArtifact(j, raw); err != nil {
			return err
		}
		seen[r.JobID] = true
	}
	for _, j := range ledger.jobs {
		if !j.State.Terminal() || j.State == Interrupted || (j.State == Succeeded && !seen[j.ID]) {
			return ErrInvalid
		}
	}
	return nil
}
