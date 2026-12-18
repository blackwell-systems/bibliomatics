//go:build linux

package cache

import (
	"fmt"
	"os"
)

func hostPressure() (PressureLevel, error) {
	if b, err := os.ReadFile("/proc/pressure/memory"); err == nil {
		return parsePSI(string(b))
	}
	b, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return PressureCritical, fmt.Errorf("%w: %v", ErrPressureUnavailable, err)
	}
	return parseMeminfo(string(b))
}
