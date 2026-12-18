//go:build darwin

package cache

import (
	"fmt"
	"syscall"
)

func hostPressure() (PressureLevel, error) {
	v, err := syscall.SysctlUint32("kern.memorystatus_vm_pressure_level")
	if err != nil {
		return PressureCritical, fmt.Errorf("%w: %v", ErrPressureUnavailable, err)
	}
	switch v {
	case 1:
		return PressureNormal, nil
	case 2:
		return PressureWarning, nil
	case 4:
		return PressureCritical, nil
	}
	return PressureCritical, fmt.Errorf("%w: unknown kern.memorystatus_vm_pressure_level %d", ErrPressureUnavailable, v)
}
