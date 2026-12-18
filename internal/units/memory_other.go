//go:build !linux && !darwin

package units

// groupRSS is unavailable without process groups.
func groupRSS(int) float64 { return 0 }
