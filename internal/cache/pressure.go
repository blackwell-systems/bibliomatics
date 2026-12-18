package cache

import (
	"errors"
	"fmt"
)

// PressureLevel is the host's memory pressure as the batch scheduler sees it.
type PressureLevel int

const (
	PressureNormal PressureLevel = iota
	PressureWarning
	PressureCritical
)

func (l PressureLevel) String() string {
	switch l {
	case PressureNormal:
		return "normal"
	case PressureWarning:
		return "warning"
	case PressureCritical:
		return "critical"
	}
	return fmt.Sprintf("level-%d", int(l))
}

// PressureSource reports current host memory pressure. Tests inject a fake.
type PressureSource interface {
	Pressure() (PressureLevel, error)
}

// ErrPressureUnavailable means the host offers no supported pressure signal.
var ErrPressureUnavailable = errors.New("host memory pressure unavailable")

// HostPressure reads the operating system's memory pressure signal:
// macOS kern.memorystatus_vm_pressure_level (1 normal, 2 warning, 4
// critical); Linux /proc/pressure/memory (critical when the "full" 10-second
// average is at least 10%, warning when the "some" average is at least 10%)
// or, without pressure stall information, MemAvailable as a share of
// MemTotal (critical below 5%, warning below 15%). Other platforms report
// ErrPressureUnavailable.
type HostPressure struct{}

func (HostPressure) Pressure() (PressureLevel, error) { return hostPressure() }

// FuncPressure adapts a function to PressureSource.
type FuncPressure func() (PressureLevel, error)

func (f FuncPressure) Pressure() (PressureLevel, error) { return f() }
