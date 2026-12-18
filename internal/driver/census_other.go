//go:build !linux && !darwin

package driver

import "errors"

// ProcessTypes is not available on this platform.
func (b *Browser) ProcessTypes() (map[string]int, error) {
	return nil, errors.New("process census needs linux or darwin")
}
