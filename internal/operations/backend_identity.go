package operations

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
)

// backendIdentity is trusted registration metadata. The all-zero value
// is the original Docker v1 profile, not automatic backend selection.
// Explicit identities are hashed into a v2 plan; old plans, states and
// receipts keep their original byte representation.
type backendIdentity struct {
	Kind               string `json:"kind"`
	PolicyVersion      int    `json:"policy_version"`
	ExecutableSHA256   string `json:"executable_sha256"`
	RuntimeScopeSHA256 string `json:"runtime_scope_sha256"`
}

func (b backendIdentity) valid() bool {
	return b == (backendIdentity{}) ||
		((b.Kind == "docker" || b.Kind == "podman") && b.PolicyVersion == 1 &&
			digestPattern.MatchString(b.ExecutableSHA256) &&
			digestPattern.MatchString(b.RuntimeScopeSHA256))
}

// This observes a trusted, fixed local executable before use. It is not
// protection against a privileged host replacing it after verification.
const maxRuntimeExecutableBytes = 256 << 20

func runtimeExecutableDigest(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", errors.Join(ErrBackendUnavailable, err)
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Size() <= 0 || st.Size() > maxRuntimeExecutableBytes {
		return "", ErrBackendUnavailable
	}
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(f, maxRuntimeExecutableBytes+1))
	if err != nil || n != st.Size() {
		return "", ErrBackendUnavailable
	}
	current, err := os.Stat(path)
	if err != nil || !os.SameFile(st, current) || st.Size() != current.Size() || !st.ModTime().Equal(current.ModTime()) {
		return "", ErrBackendUnavailable
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func verifyRuntimeExecutable(path, expected string) error {
	actual, err := runtimeExecutableDigest(path)
	if err != nil || !digestPattern.MatchString(expected) || actual != expected {
		return errors.Join(ErrBackendUnavailable, err)
	}
	return nil
}
