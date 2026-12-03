package operations

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type fakeRecoveryDaemon struct {
	id      string
	inspect string
	err     error
	removed []string
}

func (d *fakeRecoveryDaemon) control(_ context.Context, args ...string) ([]byte, error) {
	if d.err != nil {
		return nil, d.err
	}
	switch args[0] {
	case "ps":
		return []byte(d.id), nil
	case "container":
		return []byte(d.inspect), nil
	default:
		return nil, ErrInvalid
	}
}

func (d *fakeRecoveryDaemon) remove(id string) error {
	d.removed = append(d.removed, id)
	d.id = ""
	return nil
}

func TestReconcileExactOwnership(t *testing.T) {
	j := Job{ID: strings.Repeat("a", 32), State: Interrupted, BindingSHA256: digest("b"), ToolchainSHA256: digest("c"), ContainerID: digest("d")}
	j.ExecutionName = "booktool-job-" + j.ID
	image := "sha256:" + j.ToolchainSHA256
	inspect := j.ContainerID + " /" + j.ExecutionName + " " + image + " " +
		`{"org.booktool.restricted-parser":"true","org.booktool.job":"` + j.ID + `","org.booktool.binding":"` + j.BindingSHA256 + `"}`
	ctx := context.Background()
	for _, tc := range []struct {
		name    string
		id      string
		inspect string
		err     error
	}{
		{"wrong-id", digest("e"), inspect, nil},
		{"wrong-label", j.ContainerID, strings.Replace(inspect, j.BindingSHA256, digest("f"), 1), nil},
		{"wrong-image", j.ContainerID, strings.Replace(inspect, image, "sha256:"+digest("f"), 1), nil},
		{"daemon-unavailable", j.ContainerID, inspect, ErrBackendUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := &fakeRecoveryDaemon{id: tc.id, inspect: tc.inspect, err: tc.err}
			if _, err := reconcileKnown(ctx, d, j, image); !errors.Is(err, ErrQuarantined) || len(d.removed) != 0 {
				t.Fatal("uncertain ownership allowed removal", err, d.removed)
			}
		})
	}
	d := &fakeRecoveryDaemon{id: j.ContainerID, inspect: inspect}
	out, err := reconcileKnown(ctx, d, j, image)
	if err != nil || !out.Removed || !out.Absent || len(d.removed) != 1 || d.removed[0] != j.ContainerID {
		t.Fatal(out, err, d.removed)
	}
	out, err = reconcileKnown(ctx, d, j, image)
	if err != nil || out.Removed || !out.Absent || len(d.removed) != 1 {
		t.Fatal("cleanup replay not idempotent", out, err)
	}
	j.ContainerID = ""
	if _, err := reconcileKnown(ctx, d, j, image); !errors.Is(err, ErrQuarantined) {
		t.Fatal("ambiguous create accepted", err)
	}
}
