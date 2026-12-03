package operations

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
)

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

func (b dockerParserBackend) reconcile(ctx context.Context, dir string, j Job, p parserProfile) (recoveryObservation, error) {
	if b.identity != p.backend || j.BackendKind != p.backend.Kind || (b.identity != (backendIdentity{}) && j.DaemonSHA256 != b.identity.RuntimeScopeSHA256) {
		return recoveryObservation{}, ErrQuarantined
	}
	if err := b.available(); err != nil {
		return recoveryObservation{}, errors.Join(ErrQuarantined, err)
	}
	d := dockerCLI{binary: dockerExecutable, config: dir, expected: j.DaemonSHA256}
	return reconcileKnown(ctx, d, j, p.imageID)
}
