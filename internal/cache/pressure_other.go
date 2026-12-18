//go:build !linux && !darwin

package cache

func hostPressure() (PressureLevel, error) {
	return PressureCritical, ErrPressureUnavailable
}
