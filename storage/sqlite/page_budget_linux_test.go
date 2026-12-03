//go:build linux && cgo

package sqlite

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/blackwell-systems/bibliomatics/internal/persistence"
)

// Observe actual allocated blocks and logical file sizes at a native
// precommit boundary. Measurements are fixture evidence, not a universal
// SQLite VFS bound or a reservation of ext4 free blocks.
func TestSQLitePageBudgetAndJournalGrowth(t *testing.T) {
	ctx := context.Background()
	dir := filepath.Join(t.TempDir(), "store")
	s, previous := seed(t, dir)
	db := filepath.Join(dir, "state.sqlite")
	var peakBytes, peakBlocks int64
	observe := func() {
		t.Helper()
		var logical, allocated int64
		for _, name := range []string{db, db + "-journal"} {
			info, err := os.Lstat(name)
			if os.IsNotExist(err) && name != db {
				continue
			}
			if err != nil {
				t.Fatal(err)
			}
			st, ok := info.Sys().(*syscall.Stat_t)
			if !ok || !private(info, false) || st.Blocks < 0 {
				t.Fatal("unexpected database allocation")
			}
			if name == db && info.Size() > stateMaxDB {
				t.Fatal("database exceeded page budget", info.Size())
			}
			logical += info.Size()
			allocated += st.Blocks * 512
		}
		if logical > peakBytes {
			peakBytes = logical
		}
		if allocated > peakBlocks {
			peakBlocks = allocated
		}
		// Regression ceiling for the measured test fixture only.
		if logical > 96<<20 || allocated > 96<<20 {
			t.Fatal("unexpected fixture growth", logical, allocated)
		}
	}
	for i, size := range []int{persistence.MaxGenerationBytes, persistence.MaxGenerationBytes, 1, persistence.MaxGenerationBytes, persistence.MaxGenerationBytes, 1, persistence.MaxGenerationBytes} {
		next := generation(t, previous.Identity.Revision+1, bytes.Repeat([]byte{byte(i + 1)}, size))
		s.testHook = func(stage string) error {
			observe()
			return nil
		}
		if out, err := s.CompareAndCommit(ctx, previous.Identity, next); out != persistence.Committed || err != nil {
			t.Fatal(out, err)
		}
		observe()
		if _, err := os.Lstat(db + "-journal"); !os.IsNotExist(err) {
			t.Fatal("rollback journal survived successful DELETE commit", err)
		}
		got, err := s.Load(ctx)
		if err != nil || got.Identity != next.Identity || !bytes.Equal(got.Bytes, next.Bytes) {
			t.Fatal("generation mismatch", err)
		}
		previous = next
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	var limit int
	if err := reopened.db.QueryRowContext(ctx, "PRAGMA max_page_count").Scan(&limit); err != nil || limit != stateMaxPages {
		t.Fatal("page budget not restored", limit, err)
	}
	got, err := reopened.Load(ctx)
	if err != nil || got.Identity != previous.Identity {
		t.Fatal("reopen changed generation", err)
	}
	t.Logf("page_size=%d max_pages=%d observed_peak_logical=%d observed_peak_allocated=%d", statePageBytes, stateMaxPages, peakBytes, peakBlocks)
}
