package operations

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// This observation is deliberately weaker than proof of global cleanup.
// A replaced daemon, delayed ambiguous create, or privileged host mutation
// is outside the initial contract. It never grants execution authority.
// RecoveryRecord is historical evidence of a successful exact-identity
// absence observation. It is not a live daemon status or authorization.
type RecoveryRecord struct {
	ContainerID string `json:"container_id"`
	Removed     bool   `json:"removed"`
	Absent      bool   `json:"absent"`
	Revision    uint64 `json:"revision"`
}

type recoveryObservation struct {
	ContainerID string
	Removed     bool
	Absent      bool
}

type daemonControl interface {
	control(context.Context, ...string) ([]byte, error)
	remove(string) error
}

func ownedContainer(raw []byte, j Job, image string) bool {
	fields := strings.SplitN(strings.TrimSpace(string(raw)), " ", 4)
	if len(fields) != 4 || fields[0] != j.ContainerID || fields[1] != "/"+j.ExecutionName || fields[2] != image {
		return false
	}
	var labels map[string]string
	return json.Unmarshal([]byte(fields[3]), &labels) == nil &&
		labels["org.booktool.restricted-parser"] == "true" &&
		labels["org.booktool.job"] == j.ID &&
		labels["org.booktool.binding"] == j.BindingSHA256
}

// reconcileKnown removes only an exact persisted container ID after
// confirming the identity, name, immutable image and ownership labels.
// Unknown/ambiguous creation is always left for explicit operator recovery.
func reconcileKnown(ctx context.Context, d daemonControl, j Job, image string) (recoveryObservation, error) {
	if j.State != Interrupted || !jobIDPattern.MatchString(j.ID) ||
		j.ExecutionName != "booktool-job-"+j.ID || !digestPattern.MatchString(j.ContainerID) ||
		!digestPattern.MatchString(j.BindingSHA256) || image != "sha256:"+j.ToolchainSHA256 {
		return recoveryObservation{}, ErrQuarantined
	}
	if err := verifyDaemon(ctx, d, j.DaemonSHA256); err != nil {
		return recoveryObservation{}, err
	}
	// The exact name also must not resolve to a different container.
	list := func() (string, error) {
		raw, err := d.control(ctx, "ps", "-a", "--no-trunc", "--filter", "name=^/"+j.ExecutionName+"$", "--format", "{{.ID}}")
		if err != nil {
			return "", errors.Join(ErrQuarantined, err)
		}
		return strings.TrimSpace(string(raw)), nil
	}
	id, err := list()
	if err != nil || (id != "" && id != j.ContainerID) {
		return recoveryObservation{}, ErrQuarantined
	}
	raw, err := d.control(ctx, "ps", "-a", "--no-trunc", "--filter", "id="+j.ContainerID, "--format", "{{.ID}}")
	if err != nil || strings.TrimSpace(string(raw)) != id {
		return recoveryObservation{}, ErrQuarantined
	}
	if id == "" {
		if err := verifyDaemon(ctx, d, j.DaemonSHA256); err != nil {
			return recoveryObservation{}, err
		}
		return recoveryObservation{ContainerID: j.ContainerID, Absent: true}, nil
	}
	raw, err = d.control(ctx, "container", "inspect", "--format", "{{.Id}} {{.Name}} {{.Image}} {{json .Config.Labels}}", id)
	if err != nil || !ownedContainer(raw, j, image) {
		return recoveryObservation{}, ErrQuarantined
	}
	if err := verifyDaemon(ctx, d, j.DaemonSHA256); err != nil {
		return recoveryObservation{}, err
	}
	if err := d.remove(id); err != nil {
		return recoveryObservation{}, errors.Join(ErrQuarantined, err)
	}
	if id, err := list(); err != nil || id != "" {
		return recoveryObservation{}, ErrQuarantined
	}
	if err := verifyDaemon(ctx, d, j.DaemonSHA256); err != nil {
		return recoveryObservation{}, err
	}
	return recoveryObservation{ContainerID: j.ContainerID, Removed: true, Absent: true}, nil
}

// reconcileInterrupted is an internal operator-only cleanup primitive. It
// neither resumes execution nor removes uncertain scratch or clears the
// persistent quarantine. It is not exposed by any public command or tool.
func (m *managedParser) reconcileInterrupted(ctx context.Context, id string) (recoveryObservation, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.active) != 0 {
		return recoveryObservation{}, ErrCapacity
	}
	if err := m.store.holdRecovery(); err != nil {
		return recoveryObservation{}, err
	}
	defer m.store.releaseRecovery()
	j, err := m.store.Status(id)
	if err != nil {
		return recoveryObservation{}, err
	}
	if j.Operation != m.operation || j.State != Interrupted || j.ContainerID == "" || j.DaemonSHA256 == "" {
		return recoveryObservation{}, ErrQuarantined
	}
	dir := filepath.Join(m.store.dir, "recovery-"+j.ID)
	if err := os.Mkdir(dir, 0700); err != nil {
		return recoveryObservation{}, errors.Join(ErrQuarantined, err)
	}
	// Leave no recovery credentials or config. This path is not manuscript
	// controlled; if removal fails, report uncertainty rather than success.
	d := dockerCLI{binary: "/usr/bin/docker", config: dir, expected: j.DaemonSHA256}
	observation, err := reconcileKnown(ctx, d, j, m.profile.imageID)
	if cleanupErr := os.RemoveAll(dir); cleanupErr != nil {
		return recoveryObservation{}, errors.Join(ErrQuarantined, err, cleanupErr)
	}
	if err != nil {
		return recoveryObservation{}, err
	}
	if err := m.store.recordRecovery(j.ID, observation); err != nil {
		return recoveryObservation{}, errors.Join(ErrQuarantined, err)
	}
	return observation, nil
}

// recordRecovery commits the first successful observation with the terminal
// job and its history. Later cleanup requests recheck the daemon but do not
// overwrite the historical record or change the interrupted outcome.
func (s *durableStore) recordRecovery(id string, observed recoveryObservation) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, err := s.clone()
	if err != nil {
		return err
	}
	j, err := l.Status(id)
	if err != nil {
		return err
	}
	if j.State != Interrupted || !observed.Absent || observed.ContainerID != j.ContainerID || !digestPattern.MatchString(j.ContainerID) {
		return ErrInvalid
	}
	if j.Recovery != nil {
		return nil
	}
	j.Recovery = &RecoveryRecord{ContainerID: observed.ContainerID, Removed: observed.Removed, Absent: true, Revision: s.revision + 1}
	l.jobs[j.ID] = j
	return s.persist(l, s.revision+1)
}
