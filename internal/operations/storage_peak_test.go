package operations

import (
	"errors"
	"math"
	"testing"
)

func TestStoragePeakHeadroom(t *testing.T) {
	nodes := storageInputNodes([]string{"a/b/c.adoc", "a/b/d.go", "a/e.go"})
	if nodes != 5 {
		t.Fatal("incorrect distinct file/directory count", nodes)
	}
	if storageInputNodes([]string{"../outside"}) != 0 {
		t.Fatal("invalid path counted")
	}
	d := parserDemand(SnapshotLimits{Files: 3, FileBytes: 1 << 20, Bytes: 2 << 20})
	one, oneInodes, err := storagePeakHeadroom(resourceVector{}, d, nodes)
	if err != nil {
		t.Fatal(err)
	}
	two, twoInodes, err := storagePeakHeadroom(d, d, nodes)
	if err != nil || two <= one || twoInodes <= oneInodes {
		t.Fatal(one, two, oneInodes, twoInodes, err)
	}
	if two-one != uint64(2<<20)+maxResultBytes+(nodes+16)*(16<<10)+(1<<20) || twoInodes-oneInodes != nodes+16 {
		t.Fatal("peer demand not accounted")
	}
	bad := d
	bad[resourceStaging] = math.MaxUint64
	if _, _, err := storagePeakHeadroom(d, bad, nodes); !errors.Is(err, ErrCapacity) {
		t.Fatal("overflow accepted", err)
	}
	if _, _, err := storagePeakHeadroom(d, d, 0); !errors.Is(err, ErrInvalid) {
		t.Fatal("missing node budget accepted", err)
	}
}
