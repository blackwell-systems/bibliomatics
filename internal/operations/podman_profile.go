package operations

import "path/filepath"

// Private operator-provisioned local paths, bound to the registration plan.
// Not transport inputs. Linux observation verifies ownership and identity.
type podmanScope struct {
	Home, GraphRoot, RunRoot string
}

func (p parserProfile) validBackendScope() bool {
	if p.backend.Kind != "podman" {
		return p.podman == (podmanScope{})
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
	return true
}
