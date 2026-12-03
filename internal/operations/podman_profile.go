package operations

import "path/filepath"

const (
	podmanAggregateSlice = "bibliomatics.slice"
	podmanOwnerService   = "bibliomatics-owner.service"
)

// Private operator-provisioned local paths, bound to the registration plan.
// Not transport inputs. Linux observation verifies ownership and identity.
type podmanScope struct {
	Home, GraphRoot, RunRoot string
}

func (p parserProfile) validBackendScope() bool {
	if p.backend.Kind != "podman" {
		return p.podman == (podmanScope{}) && p.podmanStorage == (podmanStoragePolicy{}) && p.podmanAggregate == (podmanAggregatePolicy{}) && !p.podmanParallel && !p.podmanOwner
	}
	if p.hostEnvelope {
		return false
	}
	s := p.podman
	if !s.disjoint() {
		return false
	}
	for _, path := range []string{s.Home, s.GraphRoot, s.RunRoot} {
		if !filepath.IsAbs(path) || filepath.Clean(path) != path || path == "/" {
			return false
		}
	}
	return p.podmanStorage.valid(s) && p.podmanAggregate.valid(p.podmanStorage) &&
		(!p.podmanParallel || p.podmanAggregate != (podmanAggregatePolicy{})) &&
		(!p.podmanOwner || p.podmanAggregate != (podmanAggregatePolicy{}))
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

// Optional v5 policy binds the reviewed rootless user-systemd slice.
// It requires the dedicated runtime-root storage policy as well.
type podmanAggregatePolicy struct {
	Cgroup   string
	Identity string
}

func (p podmanAggregatePolicy) valid(storage podmanStoragePolicy) bool {
	if p == (podmanAggregatePolicy{}) {
		return true
	}
	return storage != (podmanStoragePolicy{}) && filepath.IsAbs(p.Cgroup) &&
		filepath.Clean(p.Cgroup) == p.Cgroup && filepath.Base(p.Cgroup) == podmanAggregateSlice &&
		digestPattern.MatchString(p.Identity)
}

// Independent storage roots must not contain each other. The public
// profile additionally fixes these as siblings under a whole mount.
func (s podmanScope) disjoint() bool {
	return !podmanPathsOverlap(s.Home, s.GraphRoot) &&
		!podmanPathsOverlap(s.Home, s.RunRoot) &&
		!podmanPathsOverlap(s.GraphRoot, s.RunRoot)
}
