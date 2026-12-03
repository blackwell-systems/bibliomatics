package operations

import (
	"math"
	"path"
)

// Count all distinct allowlisted files and intermediate directories. The
// immutable registration already binds the allowlist; the storage profile
// additionally records this count in its durable configuration identity.
func storageInputNodes(names []string) uint64 {
	seen := map[string]bool{}
	for _, name := range names {
		for node := name; node != "."; node = path.Dir(node) {
			if !validInputPath(node) {
				return 0
			}
			seen[node] = true
		}
	}
	return uint64(len(seen))
}

// This conservative start-time headroom estimate double-counts any bytes
// already consumed by active reservations. It is not an extent allocation
// or proof of ext4 metadata behavior. The dedicated filesystem supplies the
// physical capacity boundary; actual ENOSPC still requires fail-closed handling.
func storagePeakHeadroom(used, next resourceVector, nodes uint64) (uint64, uint64, error) {
	if nodes == 0 || nodes > 262144 || next[resourceSlots] != 1 || used[resourceSlots] >= 32 {
		return 0, 0, ErrInvalid
	}
	slots := used[resourceSlots] + 1
	// Include a full additional state generation, directory and allocation
	// overhead for staged nodes, per-attempt config/scratch and result staging.
	bytes := uint64(maxStateBytes+(1<<20)) + slots*((nodes+16)*(16<<10)+(1<<20))
	inodes := 32 + slots*(nodes+16)
	for _, dimension := range []int{resourceStaging, resourceResult} {
		for _, n := range []uint64{used[dimension], next[dimension]} {
			if n > math.MaxUint64-bytes {
				return 0, 0, ErrCapacity
			}
			bytes += n
		}
	}
	return bytes, inodes, nil
}
