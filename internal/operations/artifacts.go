package operations

import (
	"bytes"
	"encoding/json"
	"errors"
)

// The first durable parser-result format is not a publication receipt.
// It binds the validated bytes to the exact admitted job. No client path,
// arbitrary filename, or unbounded output is accepted.
const maxResultBytes = 12 << 20
const maxStoredResultBytes = 128 << 20

type parserArtifact struct {
	SchemaVersion   int    `json:"schema_version"`
	JobID           string `json:"job_id"`
	BindingSHA256   string `json:"binding_sha256"`
	PlanSHA256      string `json:"plan_sha256"`
	ToolchainSHA256 string `json:"toolchain_sha256"`
	InputSHA256     string `json:"input_sha256"`
	DocumentSHA256  string `json:"document_sha256"`
	Document        []byte `json:"document"`
}

func artifactFor(j Job, document []byte) parserArtifact {
	return parserArtifact{SchemaVersion: 1, JobID: j.ID, BindingSHA256: j.BindingSHA256,
		PlanSHA256: j.PlanSHA256, ToolchainSHA256: j.ToolchainSHA256, InputSHA256: j.InputSHA256,
		DocumentSHA256: bytesDigest(document), Document: document}
}

func encodeArtifact(j Job, document []byte) ([]byte, error) {
	if !jobIDPattern.MatchString(j.ID) || len(document) == 0 || len(document) > parserOutputLimit {
		return nil, ErrInvalid
	}
	raw, err := json.Marshal(artifactFor(j, document))
	if err != nil {
		return nil, err
	}
	if len(raw) > maxResultBytes {
		return nil, ErrCapacity
	}
	return raw, nil
}

func decodeArtifact(j Job, raw []byte) (parserArtifact, error) {
	var a parserArtifact
	if len(raw) == 0 || len(raw) > maxResultBytes || json.Unmarshal(raw, &a) != nil {
		return parserArtifact{}, ErrInvalid
	}
	canonical, err := encodeArtifact(j, a.Document)
	if err != nil || !bytes.Equal(canonical, raw) {
		return parserArtifact{}, ErrInvalid
	}
	return a, nil
}

// inspectArtifacts is called under exclusive store ownership. It validates
// every committed result and accounts for orphans; it never promotes an
// orphan to success. A partial next file may be removed on recovery only.
func (s *durableStore) inspectArtifacts(recovering bool) (int64, error) {
	entries, err := s.artifactIO.inventory()
	if err != nil {
		return 0, err
	}
	var used int64
	seen := map[string]bool{}
	locations := map[artifactLocation]bool{}
	for _, entry := range entries {
		id := entry.id
		if !jobIDPattern.MatchString(id) || locations[entry] {
			return 0, ErrQuarantined
		}
		locations[entry] = true
		j, err := s.ledger.Status(id)
		if err != nil {
			return 0, ErrQuarantined
		}
		size, err := s.artifactIO.size(entry)
		if err != nil || size < 0 || size > maxResultBytes {
			return 0, ErrQuarantined
		}
		if entry.staging {
			if !recovering || (j.State != Running && j.State != Interrupted) {
				return 0, ErrQuarantined
			}
			if err := s.artifactIO.discard(entry); err != nil {
				return 0, errors.Join(ErrQuarantined, err)
			}
			continue
		}
		if j.State != Succeeded && j.State != Running && j.State != Interrupted {
			return 0, ErrQuarantined
		}
		used += size
		if used > maxStoredResultBytes {
			return 0, ErrCapacity
		}
		raw, err := s.artifactIO.read(id)
		if err != nil || int64(len(raw)) != size {
			return 0, ErrQuarantined
		}
		if _, err := decodeArtifact(j, raw); err != nil {
			return 0, ErrQuarantined
		}
		if j.State == Succeeded && bytesDigest(raw) != j.EvidenceSHA256 {
			return 0, ErrQuarantined
		}
		seen[id] = true
	}
	for id, j := range s.ledger.jobs {
		if j.State == Succeeded && !seen[id] {
			return 0, ErrQuarantined
		}
	}
	return used, nil
}

// publishArtifact installs a new private immutable-by-protocol result before
// success is committed. The exclusive lock protects the no-overwrite check.
// It is not protection from hostile writers or administrator modification.
func (s *durableStore) publishArtifact(j Job, document []byte) (digest string, err error) {
	raw, err := encodeArtifact(j, document)
	if err != nil {
		return "", err
	}
	used, err := s.inspectArtifacts(false)
	if err != nil {
		return "", err
	}
	if used+int64(len(raw)) > maxStoredResultBytes {
		return "", ErrCapacity
	}
	if err := s.artifactIO.requireAbsent(j.ID); err != nil {
		return "", err
	}
	defer func() {
		if err != nil {
			s.poisoned = true
			err = errors.Join(ErrQuarantined, err)
		}
	}()
	if err := s.artifactIO.commit(j.ID, raw, s.testHook); err != nil {
		return "", err
	}
	return bytesDigest(raw), nil
}

// finishDocument is the only durable success path. Its caller must be the
// trusted executor integration, not a transport. It revalidates the parser
// document and commits success only after immutable result publication.
// EvidenceSHA256 here identifies this private result record, not a bibliomatics
// publication evidence receipt or an approval.
func (s *durableStore) finishDocument(id, input, entry string, names []string, result parserResult) (Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, err := s.clone()
	if err != nil {
		return Job{}, err
	}
	j, err := l.Status(id)
	if err != nil {
		return Job{}, err
	}
	if j.State != Running || j.CancelRequested || j.InputSHA256 != input {
		return Job{}, ErrTransition
	}
	if len(result.Document) > parserOutputLimit {
		return Job{}, ErrCapacity
	}
	if err := validateParserDocument(result.Document, entry, names); err != nil {
		return Job{}, err
	}
	digest, err := s.publishArtifact(j, result.Document)
	if err != nil {
		if errors.Is(err, ErrQuarantined) {
			s.poisoned = true
		}
		return Job{}, err
	}
	j, err = l.finish(id, completion{exitCode: 0, cleanupProven: true, inputSHA256: input, evidenceSHA256: digest})
	if err != nil {
		s.poisoned = true
		return Job{}, errors.Join(ErrQuarantined, err)
	}
	if err := s.persist(l, s.revision+1); err != nil {
		s.poisoned = true
		return Job{}, errors.Join(ErrQuarantined, err)
	}
	return l.Status(j.ID)
}

func (s *durableStore) readResult(id string) (parserArtifact, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ready(); err != nil {
		return parserArtifact{}, err
	}
	j, err := s.ledger.Status(id)
	if err != nil {
		return parserArtifact{}, err
	}
	if j.State != Succeeded {
		return parserArtifact{}, ErrTransition
	}
	raw, err := s.artifactIO.read(j.ID)
	if err != nil || bytesDigest(raw) != j.EvidenceSHA256 {
		s.poisoned = true
		return parserArtifact{}, ErrQuarantined
	}
	a, err := decodeArtifact(j, raw)
	if err != nil {
		s.poisoned = true
		return parserArtifact{}, ErrQuarantined
	}
	return a, nil
}
