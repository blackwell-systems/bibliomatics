//go:build linux

package operations

import "errors"

// Conservative minimum free headroom, not a VFS copy size proof or
// allocation. The actual dedicated filesystem limits total consumption.
const (
	podmanStorageHeadroomBytes  = 512 << 20
	podmanStorageHeadroomInodes = 8192
)

func (b podmanParserExperiment) verifyStorage(admission bool) error {
	if b.storage == (podmanStoragePolicy{}) {
		return nil
	}
	if !b.storage.valid(b.scope) {
		return ErrQuarantined
	}
	got, err := inspectStorageEnvelope(b.storage.Mount)
	if err != nil {
		return errors.Join(ErrQuarantined, err)
	}
	var bytes, inodes uint64
	if admission {
		bytes, inodes = podmanStorageHeadroomBytes, podmanStorageHeadroomInodes
	}
	if err := checkStorageHeadroom(b.storage.Envelope, got, bytes, inodes); err != nil {
		if errors.Is(err, ErrCapacity) {
			return err
		}
		return errors.Join(ErrQuarantined, err)
	}
	return nil
}
