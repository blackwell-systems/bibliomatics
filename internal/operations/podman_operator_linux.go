//go:build linux

package operations

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// InspectPodmanOperator checks the reviewed internal owner-service profile.
// No store, container, image pull or workload execution is authorized.
// Local Podman inspection may initialize runtime metadata and the scope
// lock inode is retained. Do not run on an unrelated runtime scope.
func InspectPodmanOperator(ctx context.Context, c PodmanPreflightConfig) (PodmanPreflightReport, error) {
	var out PodmanPreflightReport
	if !c.valid() {
		return out, ErrInvalid
	}
	uid := os.Geteuid()
	if uid <= 0 {
		return out, ErrBackendUnavailable
	}
	parent := fmt.Sprintf("/user.slice/user-%d.slice/user@%d.service/%s", uid, uid, podmanAggregateSlice)
	aggregate, err := observePodmanAggregate(parent)
	if err != nil {
		return out, fmt.Errorf("aggregate slice: %w", err)
	}
	b := podmanParserExperiment{owner: true, aggregate: aggregate}
	if err := b.verifyOwner(); err != nil {
		return out, fmt.Errorf("owner service: %w", err)
	}
	got, err := inspectStorageEnvelope(c.Mount)
	if err != nil {
		return out, fmt.Errorf("dedicated storage: %w", err)
	}
	b.scope = podmanScope{Home: filepath.Join(c.Mount, "home"), GraphRoot: filepath.Join(c.Mount, "graph"), RunRoot: filepath.Join(c.Mount, "run")}
	b.storage = podmanStoragePolicy{Mount: c.Mount, Envelope: got.storageEnvelope}
	if err := b.verifyStorage(true); err != nil {
		return out, fmt.Errorf("storage headroom: %w", err)
	}
	lock, err := b.lockScope()
	if err != nil {
		return out, fmt.Errorf("exclusive runtime scope: %w", err)
	}
	defer lock.Close()
	b.executable, err = runtimeExecutableDigest(podmanExecutable)
	if err != nil {
		return out, fmt.Errorf("fixed executable: %w", err)
	}
	b.identity, err = observePodmanScope(ctx, b.scope, b.executable)
	if err != nil {
		return out, fmt.Errorf("local rootless runtime: %w", err)
	}
	if err := b.verifyScope(ctx); err != nil {
		return out, err
	}
	if current, err := b.list(ctx); err != nil || current != "" {
		return out, fmt.Errorf("runtime inventory: %w", ErrQuarantined)
	}
	raw, err := b.command(ctx, controlLimit, "image", "inspect", "--format", "{{.Id}} {{json .Config}}", c.ImageID)
	if err != nil {
		return out, fmt.Errorf("local parser image inspection: %w", err)
	}
	id, config, ok := strings.Cut(strings.TrimSpace(string(raw)), " ")
	if !ok || !validParserImage([]byte("sha256:"+strings.TrimPrefix(id, "sha256:")+" "+config), c.ImageID) {
		return out, fmt.Errorf("local parser image identity or volumes: %w", ErrBackendUnavailable)
	}
	if err := b.verifyScope(ctx); err != nil {
		return out, err
	}
	got, err = inspectStorageEnvelope(c.Mount)
	if err != nil {
		return out, err
	}
	if err := checkStorageHeadroom(b.storage.Envelope, got, podmanStorageHeadroomBytes, podmanStorageHeadroomInodes); err != nil {
		return out, err
	}
	if current, err := b.list(ctx); err != nil || current != "" {
		return out, fmt.Errorf("runtime inventory changed: %w", ErrQuarantined)
	}
	return PodmanPreflightReport{
		SchemaVersion: 1, Backend: "podman", PolicyVersion: 7,
		ExecutableSHA256: b.executable, RuntimeScopeSHA256: b.identity,
		StorageSHA256: got.Identity, AggregateSHA256: aggregate.Identity, AggregateCgroup: aggregate.Cgroup,
		StorageBytes: got.Bytes, StorageInodes: got.Inodes, AvailableBytes: got.AvailableBytes, AvailableInodes: got.AvailableInodes,
		ImageID: c.ImageID, EmptyInventory: true, ExecutionEnabled: false,
	}, nil
}
