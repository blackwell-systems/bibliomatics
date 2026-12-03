//go:build linux && cgo

// Package sqlite provides the experimental SQLite state session.
// It is integrated into the restricted internal manager, not a public selector.
package sqlite

import (
	"context"
	"database/sql"
	"encoding/binary"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/blackwell-systems/bibliomatics/internal/persistence"
	_ "github.com/mattn/go-sqlite3"
)

// Fixed logical page budget for the reviewed single-row DELETE-journal
// format. This is not a physical filesystem or journal reservation.
const (
	statePageBytes = 4096
	stateMaxPages  = 8192
	stateMaxDB     = statePageBytes * stateMaxPages
)

const schema = `CREATE TABLE generation (
 singleton INTEGER PRIMARY KEY CHECK(singleton = 1),
 revision BLOB NOT NULL CHECK(typeof(revision) = 'blob' AND length(revision) = 8),
 config TEXT NOT NULL CHECK(length(config) = 64),
 digest TEXT NOT NULL CHECK(length(digest) = 64),
 payload BLOB NOT NULL CHECK(typeof(payload) = 'blob' AND length(payload) BETWEEN 1 AND 8388608)
)`

type Session struct {
	mu          sync.Mutex
	db          *sql.DB
	lock        *os.File
	initialized bool
	poisoned    bool
	// Test-only fault injection around the native transaction.
	testHook func(string) error
}

var _ persistence.Session = (*Session)(nil)

func private(info os.FileInfo, directory bool) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || st.Uid != uint32(os.Geteuid()) {
		return false
	}
	if directory {
		return info.IsDir() && info.Mode().Perm() == 0700
	}
	return info.Mode().IsRegular() && info.Mode().Perm() == 0600 && st.Nlink == 1
}

func checkPrivate(path string, directory bool) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !private(info, directory) {
		return persistence.ErrInvalid
	}
	return nil
}

func syncDir(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}

func takeLock(path string, create bool) (*os.File, error) {
	flags := syscall.O_RDWR | syscall.O_NOFOLLOW | syscall.O_CLOEXEC | syscall.O_NONBLOCK
	if create {
		flags |= syscall.O_CREAT | syscall.O_EXCL
	}
	fd, err := syscall.Open(path, flags, 0600)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(fd), path)
	info, err := f.Stat()
	if err != nil || !private(info, false) {
		f.Close()
		return nil, persistence.ErrInvalid
	}
	if err := syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, persistence.ErrConflict
		}
		return nil, err
	}
	return f, nil
}

// Create requires a new private local directory. It leaves an empty,
// explicitly initialized session; the first commit must have revision 1.
// An interrupted creation is never automatically reset by Open.
func Create(ctx context.Context, dir string) (*Session, error) {
	return open(ctx, dir, true)
}

// Open requires an existing nonempty generation and never initializes a
// missing store. Operator provisioning and local filesystem trust remain
// prerequisites; do not put this prototype on a network filesystem.
func Open(ctx context.Context, dir string) (*Session, error) {
	return open(ctx, dir, false)
}

func open(ctx context.Context, dir string, create bool) (*Session, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !filepath.IsAbs(dir) || filepath.Clean(dir) != dir {
		return nil, persistence.ErrInvalid
	}
	parent := filepath.Dir(dir)
	resolved, err := filepath.EvalSymlinks(parent)
	if err != nil || resolved != parent {
		return nil, persistence.ErrInvalid
	}
	if create {
		if err := os.Mkdir(dir, 0700); err != nil {
			return nil, err
		}
	}
	if err := checkPrivate(dir, true); err != nil {
		return nil, err
	}
	lock, err := takeLock(filepath.Join(dir, "owner.lock"), create)
	if err != nil {
		return nil, err
	}
	s := &Session{lock: lock}
	ok := false
	defer func() {
		if !ok {
			_ = s.Close()
		}
	}()
	path := filepath.Join(dir, "state.sqlite")
	if create {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return nil, err
		}
		if err := f.Close(); err != nil {
			return nil, err
		}
	}
	if err := checkPrivate(path, false); err != nil {
		return nil, err
	}
	info, err := os.Lstat(path)
	if err != nil || info.Size() > stateMaxDB {
		return nil, errors.Join(persistence.ErrInvalid, err)
	}
	for _, suffix := range []string{"-wal", "-shm"} {
		if _, err := os.Lstat(path + suffix); !os.IsNotExist(err) {
			return nil, persistence.ErrInvalid
		}
	}
	if err := checkPrivate(path+"-journal", false); err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	uri := url.URL{Scheme: "file", Path: path}
	q := uri.Query()
	q.Set("mode", "rw")
	q.Set("cache", "private")
	q.Set("_busy_timeout", "2000")
	q.Set("_journal_mode", "DELETE")
	q.Set("_synchronous", "3")
	q.Set("_txlock", "immediate")
	uri.RawQuery = q.Encode()
	s.db, err = sql.Open("sqlite3", uri.String())
	if err != nil {
		return nil, err
	}
	s.db.SetMaxOpenConns(1)
	s.db.SetMaxIdleConns(1)
	var journal string
	var synchronous int
	if err := s.db.QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&journal); err != nil {
		return nil, err
	}
	if err := s.db.QueryRowContext(ctx, "PRAGMA synchronous").Scan(&synchronous); err != nil {
		return nil, err
	}
	if journal != "delete" || synchronous != 3 {
		return nil, persistence.ErrInvalid
	}
	if create {
		if _, err := s.db.ExecContext(ctx, "PRAGMA page_size = 4096"); err != nil {
			return nil, err
		}
	}
	if err := enforcePageBudget(ctx, s.db); err != nil {
		return nil, err
	}
	if create {
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return nil, err
		}
		defer tx.Rollback()
		if err := enforcePageBudget(ctx, tx); err != nil {
			return nil, err
		}
		if _, err := tx.ExecContext(ctx, schema); err != nil {
			return nil, err
		}
		if _, err := tx.ExecContext(ctx, "PRAGMA user_version = 1"); err != nil {
			return nil, err
		}
		if err := tx.Commit(); err != nil {
			return nil, errors.Join(persistence.ErrUnknown, err)
		}
		if err := syncDir(dir); err != nil {
			return nil, err
		}
		if err := syncDir(parent); err != nil {
			return nil, err
		}
	}
	var version int
	if err := s.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return nil, err
	}
	if version != 1 {
		return nil, persistence.ErrInvalid
	}
	if !create {
		if _, err := read(ctx, s.db); err != nil {
			return nil, err
		}
		s.initialized = true
	}
	ok = true
	return s, nil
}

type queryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// The setting is connection-local. Reapply and verify on the actual
// transaction connection before mutation, not only at session open.
func enforcePageBudget(ctx context.Context, q queryer) error {
	var pageSize, count, limit int
	if err := q.QueryRowContext(ctx, "PRAGMA page_size").Scan(&pageSize); err != nil {
		return err
	}
	if err := q.QueryRowContext(ctx, "PRAGMA page_count").Scan(&count); err != nil {
		return err
	}
	if pageSize != statePageBytes || count < 0 || count > stateMaxPages {
		return persistence.ErrInvalid
	}
	if err := q.QueryRowContext(ctx, "PRAGMA max_page_count = 8192").Scan(&limit); err != nil {
		return err
	}
	if limit != stateMaxPages {
		return persistence.ErrInvalid
	}
	return nil
}

func revisionBytes(revision uint64) []byte {
	var raw [8]byte
	binary.BigEndian.PutUint64(raw[:], revision)
	return raw[:]
}

func read(ctx context.Context, q queryer) (persistence.Generation, error) {
	var g persistence.Generation
	var revision []byte
	var size int64
	err := q.QueryRowContext(ctx, "SELECT revision, config, digest, length(payload), substr(payload, 1, ?) FROM generation WHERE singleton = 1",
		persistence.MaxGenerationBytes+1).Scan(&revision, &g.Identity.Config, &g.Identity.Digest, &size, &g.Bytes)
	if errors.Is(err, sql.ErrNoRows) {
		return persistence.Generation{}, persistence.ErrAbsent
	}
	if err != nil {
		return persistence.Generation{}, err
	}
	if len(revision) != 8 || size != int64(len(g.Bytes)) || size > persistence.MaxGenerationBytes {
		return persistence.Generation{}, persistence.ErrInvalid
	}
	g.Identity.Revision = binary.BigEndian.Uint64(revision)
	if err := g.Validate(); err != nil {
		return persistence.Generation{}, err
	}
	return g, nil
}

func (s *Session) ready() error {
	if s.db == nil {
		return persistence.ErrClosed
	}
	if s.poisoned {
		return persistence.ErrUnknown
	}
	return nil
}

func (s *Session) Load(ctx context.Context) (persistence.Generation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ready(); err != nil {
		return persistence.Generation{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	g, err := read(ctx, s.db)
	if err != nil && s.initialized && (errors.Is(err, persistence.ErrAbsent) || errors.Is(err, persistence.ErrInvalid)) {
		s.poisoned = true
	}
	return g, err
}

func (s *Session) CompareAndCommit(ctx context.Context, expected persistence.Identity, next persistence.Generation) (persistence.Outcome, error) {
	return s.compareAndCommit(ctx, expected, next, false)
}

// SeedMigration creates only a fresh provider directory under an inert
// destination. The core must verify source retirement before publishing
// the destination manager lock. This is not a normal state transition.
func SeedMigration(ctx context.Context, dir string, g persistence.Generation) error {
	if err := g.Validate(); err != nil {
		return err
	}
	s, err := Create(ctx, dir)
	if err != nil {
		return err
	}
	out, err := s.compareAndCommit(ctx, persistence.Identity{}, g, true)
	if err == nil && out != persistence.Committed {
		err = persistence.ErrUnknown
	}
	if err == nil {
		got, loadErr := s.Load(ctx)
		if loadErr != nil || got.Identity != g.Identity {
			err = errors.Join(persistence.ErrUnknown, loadErr)
		}
	}
	return errors.Join(err, s.Close())
}

func (s *Session) compareAndCommit(ctx context.Context, expected persistence.Identity, next persistence.Generation, importing bool) (persistence.Outcome, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ready(); err != nil {
		return persistence.Unknown, err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return persistence.Refused, err
	}
	if importing {
		if expected != (persistence.Identity{}) || s.initialized {
			return persistence.Refused, persistence.ErrConflict
		}
		if err := next.Validate(); err != nil {
			return persistence.Refused, err
		}
	} else if err := persistence.ValidateSuccessor(expected, next); err != nil {
		return persistence.Refused, err
	}
	// Only a newly created, never-initialized session may publish revision
	// one. A disappeared row in an existing session is corruption, not a
	// new store. Never reset an idempotency history in place.
	if s.initialized == (expected == (persistence.Identity{})) {
		return persistence.Refused, persistence.ErrConflict
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return persistence.Refused, err
	}
	defer tx.Rollback()
	if err := enforcePageBudget(ctx, tx); err != nil {
		s.poisoned = true
		return persistence.Refused, err
	}
	current, err := read(ctx, tx)
	if err != nil && !errors.Is(err, persistence.ErrAbsent) {
		if s.initialized && errors.Is(err, persistence.ErrInvalid) {
			s.poisoned = true
		}
		return persistence.Refused, err
	}
	if current.Identity != expected {
		if s.initialized && errors.Is(err, persistence.ErrAbsent) {
			s.poisoned = true
		}
		return persistence.Refused, persistence.ErrConflict
	}
	unknown := func(err error) (persistence.Outcome, error) {
		s.poisoned = true
		return persistence.Unknown, errors.Join(persistence.ErrUnknown, err)
	}
	var result sql.Result
	if expected == (persistence.Identity{}) {
		result, err = tx.ExecContext(ctx, "INSERT INTO generation(singleton, revision, config, digest, payload) VALUES(1, ?, ?, ?, ?)",
			revisionBytes(next.Identity.Revision), next.Identity.Config, next.Identity.Digest, next.Bytes)
	} else {
		result, err = tx.ExecContext(ctx, "UPDATE generation SET revision = ?, config = ?, digest = ?, payload = ? WHERE singleton = 1 AND revision = ? AND config = ? AND digest = ?",
			revisionBytes(next.Identity.Revision), next.Identity.Config, next.Identity.Digest, next.Bytes,
			revisionBytes(expected.Revision), expected.Config, expected.Digest)
	}
	if err != nil {
		return unknown(err)
	}
	count, err := result.RowsAffected()
	if err != nil || count != 1 {
		return unknown(fmt.Errorf("unexpected affected rows %d: %v", count, err))
	}
	if s.testHook != nil {
		if err := s.testHook("before-commit"); err != nil {
			return unknown(err)
		}
	}
	if err := tx.Commit(); err != nil {
		return unknown(err)
	}
	s.initialized = true
	if s.testHook != nil {
		if err := s.testHook("after-commit"); err != nil {
			return unknown(err)
		}
	}
	return persistence.Committed, nil
}

func (s *Session) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db != nil {
		if err := s.db.Close(); err != nil {
			return err
		}
		s.db = nil
	}
	if s.lock == nil {
		return nil
	}
	err := s.lock.Close()
	s.lock = nil
	return err
}

// LocalFactory is used only by the internal experimental manager harness.
// The manager owns the parent lock; this session owns a distinct nested
// provider lock. The manager closes the provider before releasing itself.
func LocalFactory(ctx context.Context, dir string, create bool) (persistence.Session, error) {
	if create {
		return Create(ctx, dir)
	}
	return Open(ctx, dir)
}
