//go:build linux

package operations

import (
	"context"
	"os"
	"testing"
)

func TestPodmanOperatorPreflight(t *testing.T) {
	c := PodmanPreflightConfig{Mount: "/private", ImageID: "sha256:" + digest("a")}
	if !c.valid() {
		t.Fatal("valid diagnostic input rejected")
	}
	for _, mount := range []string{"", "/", "relative", "/private/../other", "/private,other"} {
		bad := c
		bad.Mount = mount
		if bad.valid() {
			t.Fatal("invalid mount accepted", mount)
		}
	}
	if os.Getenv("BOOKTOOL_PODMAN_CLI_ENVELOPE") != "1" {
		t.Skip("requires reviewed owner-service fixture")
	}
	c.Mount = os.Getenv("BOOKTOOL_PODMAN_STORAGE_MOUNT")
	c.ImageID = os.Getenv("BOOKTOOL_PODMAN_PARSER_IMAGE")
	report, err := InspectPodmanOperator(context.Background(), c)
	if err != nil || report.ExecutionEnabled || !report.EmptyInventory || report.Backend != "podman" ||
		!digestPattern.MatchString(report.ExecutableSHA256) || !digestPattern.MatchString(report.RuntimeScopeSHA256) ||
		!digestPattern.MatchString(report.StorageSHA256) || !digestPattern.MatchString(report.AggregateSHA256) {
		t.Fatal("diagnostic failed", report, err)
	}
	c.ImageID = "sha256:" + digest("0")
	if _, err := InspectPodmanOperator(context.Background(), c); err == nil {
		t.Fatal("missing image accepted")
	}
}
