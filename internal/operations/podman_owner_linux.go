//go:build linux

package operations

import (
	"errors"
	"os"
	"strings"
)

// The fixed service may restart; its placement is checked again on each
// invocation. The parent slice identity is separately pinned to the plan.
func podmanOwnerMembership(parent string, raw []byte) bool {
	return podmanAggregateDescendant(parent, parent+"/"+podmanOwnerService) &&
		strings.TrimSpace(string(raw)) == "0::"+parent+"/"+podmanOwnerService
}

func (b podmanParserExperiment) verifyOwner() error {
	if !b.owner {
		return nil
	}
	raw, err := os.ReadFile("/proc/self/cgroup")
	if err != nil || os.Geteuid() <= 0 || !podmanOwnerMembership(b.aggregate.Cgroup, raw) {
		return errors.Join(ErrQuarantined, err)
	}
	return b.verifyAggregate()
}
