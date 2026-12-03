package operations

import (
	"path/filepath"
	"strings"

	"github.com/blackwell-systems/bibliomatics/internal/workspace"
)

// Trusted operator inputs to a diagnostic, not an execution registration.
// Runtime roots are fixed immediate children of the dedicated mount.
type PodmanPreflightConfig struct {
	Mount   string
	ImageID string
}

func (c PodmanPreflightConfig) valid() bool {
	return c.Mount != "/" && filepath.IsAbs(c.Mount) && filepath.Clean(c.Mount) == c.Mount &&
		!strings.ContainsAny(c.Mount, "\r\n\x00,") &&
		strings.HasPrefix(c.ImageID, "sha256:") && digestPattern.MatchString(strings.TrimPrefix(c.ImageID, "sha256:"))
}

// A successful observation is not an authorization or durable guarantee.
// Values may change between preflight and execution.
type PodmanPreflightReport struct {
	SchemaVersion      int    `json:"schema_version"`
	Backend            string `json:"backend"`
	PolicyVersion      int    `json:"policy_version"`
	ExecutableSHA256   string `json:"executable_sha256"`
	RuntimeScopeSHA256 string `json:"runtime_scope_sha256"`
	StorageSHA256      string `json:"storage_sha256"`
	AggregateSHA256    string `json:"aggregate_sha256"`
	AggregateCgroup    string `json:"aggregate_cgroup"`
	StorageBytes       uint64 `json:"storage_bytes"`
	StorageInodes      uint64 `json:"storage_inodes"`
	AvailableBytes     uint64 `json:"available_bytes"`
	AvailableInodes    uint64 `json:"available_inodes"`
	ImageID            string `json:"image_id"`
	EmptyInventory     bool   `json:"empty_inventory"`
	ExecutionEnabled   bool   `json:"execution_enabled"`
}

// Pin the reviewed observation, excluding volatile free capacity. Reopen
// must not require an empty inventory; interrupted jobs need recovery.
func samePodmanPreflight(a, b PodmanPreflightReport) bool {
	a.AvailableBytes, a.AvailableInodes = 0, 0
	b.AvailableBytes, b.AvailableInodes = 0, 0
	return a == b
}

func (r PodmanPreflightReport) valid(image string) bool {
	return r.SchemaVersion == 1 && r.Backend == "podman" && r.PolicyVersion == 7 &&
		r.ImageID == image && r.EmptyInventory && !r.ExecutionEnabled &&
		digestPattern.MatchString(r.ExecutableSHA256) && digestPattern.MatchString(r.RuntimeScopeSHA256) &&
		digestPattern.MatchString(r.StorageSHA256) && digestPattern.MatchString(r.AggregateSHA256) &&
		r.StorageBytes > 0 && r.StorageInodes > 0 && r.AvailableBytes <= r.StorageBytes &&
		r.AvailableInodes <= r.StorageInodes && r.AvailableBytes >= 512<<20 && r.AvailableInodes >= 8192 &&
		filepath.IsAbs(r.AggregateCgroup) && filepath.Clean(r.AggregateCgroup) == r.AggregateCgroup &&
		filepath.Base(r.AggregateCgroup) == podmanAggregateSlice
}

func podmanPathsOverlap(a, b string) bool {
	contains := func(parent, child string) bool {
		rel, err := filepath.Rel(parent, child)
		return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
	}
	return contains(a, b) || contains(b, a)
}

func bindPodmanOperator(c OperatorConfig, root workspace.Root) (parserProfile, error) {
	if !(PodmanPreflightConfig{Mount: c.RuntimeMount, ImageID: c.ImageID}).valid() ||
		c.PodmanReport == nil || !c.PodmanReport.valid(c.ImageID) ||
		podmanPathsOverlap(c.RuntimeMount, string(root)) || podmanPathsOverlap(c.RuntimeMount, c.Store) {
		return parserProfile{}, ErrInvalid
	}
	r := *c.PodmanReport
	p := parserProfile{
		imageID:         c.ImageID,
		entry:           c.Entry,
		backend:         backendIdentity{Kind: "podman", PolicyVersion: 1, ExecutableSHA256: r.ExecutableSHA256, RuntimeScopeSHA256: r.RuntimeScopeSHA256},
		podman:          podmanScope{Home: filepath.Join(c.RuntimeMount, "home"), GraphRoot: filepath.Join(c.RuntimeMount, "graph"), RunRoot: filepath.Join(c.RuntimeMount, "run")},
		podmanStorage:   podmanStoragePolicy{Mount: c.RuntimeMount, Envelope: storageEnvelope{Identity: r.StorageSHA256, Bytes: r.StorageBytes, Inodes: r.StorageInodes}},
		podmanAggregate: podmanAggregatePolicy{Cgroup: r.AggregateCgroup, Identity: r.AggregateSHA256},
		podmanOwner:     true,
	}
	if !p.valid() {
		return parserProfile{}, ErrInvalid
	}
	return p, nil
}
