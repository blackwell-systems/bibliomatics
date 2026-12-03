package operations

import (
	"context"
	"errors"
	"strings"
)

// A Docker engine ID identifies the trusted data root, not a continuously
// available process. It is not cryptographic authentication.
func daemonIdentity(ctx context.Context, d daemonControl) (string, error) {
	raw, err := d.control(ctx, "info", "--format", "{{.ID}}")
	id := strings.TrimSpace(string(raw))
	if err != nil || len(id) == 0 || len(id) > 128 {
		return "", errors.Join(ErrBackendUnavailable, err)
	}
	for _, c := range id {
		if c <= 32 || c >= 127 {
			return "", ErrBackendUnavailable
		}
	}
	return bytesDigest([]byte("booktool-docker-engine-v1\x00" + id)), nil
}

func verifyDaemon(ctx context.Context, d daemonControl, expected string) error {
	actual, err := daemonIdentity(ctx, d)
	if err != nil || !digestPattern.MatchString(expected) || actual != expected {
		return errors.Join(ErrQuarantined, err)
	}
	return nil
}

// Bind before creation. A replacement engine cannot silently inherit
// authority from an earlier attempt in the same durable store.
func (s *durableStore) bindDaemon(id, identity string) error {
	_, err := s.transition(func(l *Ledger) (Job, error) {
		j, err := l.Status(id)
		if err != nil {
			return Job{}, err
		}
		if j.State != Running || j.ExecutionName == "" || j.DaemonSHA256 != "" ||
			j.ContainerID != "" || !digestPattern.MatchString(identity) {
			return Job{}, ErrTransition
		}
		if j.BackendKind != "" && identity != l.registrations[j.Operation].RuntimeScope {
			return Job{}, ErrQuarantined
		}
		for _, prior := range l.jobs {
			if prior.DaemonSHA256 != "" && prior.DaemonSHA256 != identity {
				return Job{}, ErrQuarantined
			}
		}
		j.DaemonSHA256 = identity
		l.jobs[id] = j
		return j, nil
	})
	return err
}
