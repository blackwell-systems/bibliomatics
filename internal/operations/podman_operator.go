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
