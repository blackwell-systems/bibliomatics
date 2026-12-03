package operations

import "path/filepath"

// Private operator-provisioned local paths, bound to the registration plan.
// Not transport inputs. Linux observation verifies ownership and identity.
type podmanScope struct {
	Home, GraphRoot, RunRoot string
}

func (p parserProfile) validBackendScope() bool {
	if p.backend.Kind != "podman" {
		return p.podman == (podmanScope{}) && p.podmanStorage == (podmanStoragePolicy{})
	}
	if p.hostEnvelope {
		return false
	}
	s := p.podman
	if s.Home == s.GraphRoot || s.Home == s.RunRoot || s.GraphRoot == s.RunRoot {
		return false
	}
	for _, path := range []string{s.Home, s.GraphRoot, s.RunRoot} {
		if !filepath.IsAbs(path) || filepath.Clean(path) != path || path == "/" {
			return false
		}
	}
	return p.podmanStorage.valid(s)
}

// Optional v4 registration extension. The operator provisions a whole
// private ext4 mount; this policy bounds the three named runtime roots,
// not the user-session runtime directory, helper processes or host.
type podmanStoragePolicy struct {
	Mount    string
	Envelope storageEnvelope
}

func (p podmanStoragePolicy) valid(s podmanScope) bool {
	if p == (podmanStoragePolicy{}) {
		return true
	}
	if p.Mount == "/" || !filepath.IsAbs(p.Mount) || filepath.Clean(p.Mount) != p.Mount ||
		!digestPattern.MatchString(p.Envelope.Identity) || p.Envelope.Bytes == 0 || p.Envelope.Inodes == 0 {
		return false
	}
	for _, path := range []string{s.Home, s.GraphRoot, s.RunRoot} {
		if filepath.Dir(path) != p.Mount {
			return false
		}
	}
	return true
}
