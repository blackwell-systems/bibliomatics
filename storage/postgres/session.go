// Package postgres is an experimental storage-only PostgreSQL adapter.
package postgres

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"regexp"
	"sync"
	"time"

	"github.com/blackwell-systems/bibliomatics/internal/persistence"
	"github.com/jackc/pgx/v5"
)

// Provision this table separately, using a trusted database administrator.
// The execution role must not have DELETE, TRUNCATE or DDL privileges.
const Schema = `CREATE TABLE public.bibliomatics_generation_v1 (
 scope text PRIMARY KEY,
 revision bytea NOT NULL CHECK(octet_length(revision) = 8),
 config text NOT NULL CHECK(length(config) = 64),
 digest text NOT NULL CHECK(length(digest) = 64),
 payload bytea NOT NULL CHECK(octet_length(payload) BETWEEN 1 AND 8388608)
)`

var scopePattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}$`)

type Session struct {
	mu          sync.Mutex
	conn        *pgx.Conn
	scope       string
	pid         uint32
	initialized bool
	restricted  bool
	poisoned    bool
	testHook    func(string) error
}

var _ persistence.Session = (*Session)(nil)

// Connect accepts only trusted launcher configuration. A dedicated
// connection holds the advisory lock for its lifetime; no pool/reconnect,
// lease expiry, or runtime ownership transfer is implemented.
func Connect(ctx context.Context, cfg *pgx.ConnConfig, scope string, create bool) (*Session, error) {
	return connect(ctx, cfg, scope, create, false)
}

// ConnectRestricted is the storage-only candidate for a reviewed deployment.
// It requires a single TLS endpoint with hostname verification, a permanent
// relation and a non-owner execution role. It grants no runtime authority.
func ConnectRestricted(ctx context.Context, cfg *pgx.ConnConfig, scope string, create bool) (*Session, error) {
	if cfg == nil || cfg.TLSConfig == nil || cfg.TLSConfig.InsecureSkipVerify ||
		cfg.TLSConfig.ServerName == "" || len(cfg.Fallbacks) != 0 {
		return nil, persistence.ErrInvalid
	}
	return connect(ctx, cfg, scope, create, true)
}

func connect(ctx context.Context, cfg *pgx.ConnConfig, scope string, create, restricted bool) (*Session, error) {
	if cfg == nil || !scopePattern.MatchString(scope) {
		return nil, persistence.ErrInvalid
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	conn, err := pgx.ConnectConfig(ctx, cfg.Copy())
	if err != nil {
		return nil, err
	}
	s := &Session{conn: conn, scope: scope, pid: conn.PgConn().PID(), restricted: restricted}
	ok := false
	defer func() {
		if !ok {
			_ = s.Close()
		}
	}()
	var primary, durable, acquired bool
	if err := conn.QueryRow(ctx, "SELECT NOT pg_is_in_recovery(), current_setting('fsync') = 'on' AND current_setting('full_page_writes') = 'on' AND current_setting('transaction_read_only') = 'off'").Scan(&primary, &durable); err != nil {
		return nil, err
	}
	if !primary || !durable {
		return nil, persistence.ErrInvalid
	}
	if err := verifyRelation(ctx, conn); err != nil {
		return nil, err
	}
	if restricted {
		if err := verifyRestrictedConnection(ctx, conn); err != nil {
			return nil, err
		}
	}
	if _, err := conn.Exec(ctx, "SET synchronous_commit = on"); err != nil {
		return nil, err
	}
	if _, err := conn.Exec(ctx, "SET statement_timeout = '10s'"); err != nil {
		return nil, err
	}
	if _, err := conn.Exec(ctx, "SET lock_timeout = '2s'"); err != nil {
		return nil, err
	}
	if err := conn.QueryRow(ctx, "SELECT pg_try_advisory_lock(hashtextextended($1, 0))", "bibliomatics-state-v1:"+scope).Scan(&acquired); err != nil {
		return nil, err
	}
	if !acquired {
		return nil, persistence.ErrConflict
	}
	_, err = read(ctx, conn, scope)
	if create {
		if err == nil {
			return nil, persistence.ErrConflict
		}
		if !errors.Is(err, persistence.ErrAbsent) {
			return nil, err
		}
	} else {
		if err != nil {
			return nil, err
		}
		s.initialized = true
	}
	ok = true
	return s, nil
}

type queryer interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

// Reject temporary, unlogged, partitioned and foreign relations. This
// checks durability prerequisites, not administrator trust or replication.
func verifyRelation(ctx context.Context, q queryer) error {
	var durable bool
	err := q.QueryRow(ctx, "SELECT c.relpersistence = 'p' AND c.relkind = 'r' AND NOT c.relispartition FROM pg_catalog.pg_class c JOIN pg_catalog.pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='public' AND c.relname='bibliomatics_generation_v1'").Scan(&durable)
	if err != nil || !durable {
		return errors.Join(persistence.ErrInvalid, err)
	}
	return nil
}

func revisionBytes(n uint64) []byte {
	var raw [8]byte
	binary.BigEndian.PutUint64(raw[:], n)
	return raw[:]
}

func read(ctx context.Context, q queryer, scope string) (persistence.Generation, error) {
	var g persistence.Generation
	var revision []byte
	var length int64
	err := q.QueryRow(ctx, "SELECT revision, config, digest, octet_length(payload), substring(payload from 1 for $2) FROM public.bibliomatics_generation_v1 WHERE scope=$1", scope, persistence.MaxGenerationBytes+1).Scan(&revision, &g.Identity.Config, &g.Identity.Digest, &length, &g.Bytes)
	if errors.Is(err, pgx.ErrNoRows) {
		return persistence.Generation{}, persistence.ErrAbsent
	}
	if err != nil {
		return persistence.Generation{}, err
	}
	if len(revision) != 8 || length != int64(len(g.Bytes)) || length > persistence.MaxGenerationBytes {
		return persistence.Generation{}, persistence.ErrInvalid
	}
	g.Identity.Revision = binary.BigEndian.Uint64(revision)
	if err := g.Validate(); err != nil {
		return persistence.Generation{}, err
	}
	return g, nil
}

func (s *Session) ready() error {
	if s.conn == nil || s.conn.IsClosed() {
		return persistence.ErrClosed
	}
	if s.poisoned || s.conn.PgConn().PID() != s.pid {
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
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if s.restricted {
		if err := verifyRestrictedConnection(ctx, s.conn); err != nil {
			s.poisoned = true
			return persistence.Generation{}, err
		}
	}
	g, err := read(ctx, s.conn, s.scope)
	if err != nil && s.initialized {
		s.poisoned = true
	}
	return g, err
}

func (s *Session) CompareAndCommit(ctx context.Context, expected persistence.Identity, next persistence.Generation) (persistence.Outcome, error) {
	return s.compareAndCommit(ctx, expected, next, false)
}

// SeedRestrictedMigration imports one historical generation only into a
// new restricted scope. Normal commits cannot initialize at a later revision.
func SeedRestrictedMigration(ctx context.Context, cfg *pgx.ConnConfig, scope string, g persistence.Generation) error {
	if err := g.Validate(); err != nil {
		return err
	}
	s, err := ConnectRestricted(ctx, cfg, scope, true)
	if err != nil {
		return err
	}
	out, err := s.compareAndCommit(ctx, persistence.Identity{}, g, true)
	if err == nil && out != persistence.Committed {
		err = persistence.ErrUnknown
	}
	if err == nil {
		got, loadErr := s.Load(ctx)
		if loadErr != nil || got.Identity != g.Identity || !bytes.Equal(got.Bytes, g.Bytes) {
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
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return persistence.Refused, err
	}
	if importing {
		if !s.restricted || s.initialized || expected != (persistence.Identity{}) {
			return persistence.Refused, persistence.ErrConflict
		}
		if err := next.Validate(); err != nil {
			return persistence.Refused, err
		}
	} else if err := persistence.ValidateSuccessor(expected, next); err != nil {
		return persistence.Refused, err
	}
	if s.initialized == (expected == (persistence.Identity{})) {
		return persistence.Refused, persistence.ErrConflict
	}
	tx, err := s.conn.Begin(ctx)
	if err != nil {
		s.poisoned = true
		return persistence.Refused, err
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = tx.Rollback(cleanup)
	}()
	// Hold a relation lock across validation and mutation; concurrent DDL
	// cannot replace the verified relation during this transaction.
	if _, err := tx.Exec(ctx, "LOCK TABLE public.bibliomatics_generation_v1 IN ROW EXCLUSIVE MODE"); err != nil {
		s.poisoned = true
		return persistence.Refused, err
	}
	if err := verifyRelation(ctx, tx); err != nil {
		s.poisoned = true
		return persistence.Refused, err
	}
	if s.restricted {
		if err := verifyRestrictedConnection(ctx, tx); err != nil {
			s.poisoned = true
			return persistence.Refused, err
		}
	}
	current, err := read(ctx, tx, s.scope)
	if err != nil && !errors.Is(err, persistence.ErrAbsent) {
		s.poisoned = true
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
	// Recheck primary and synchronous commit inside the transaction.
	var durable bool
	if err := tx.QueryRow(ctx, "SELECT NOT pg_is_in_recovery() AND current_setting('synchronous_commit') = 'on' AND current_setting('fsync') = 'on' AND current_setting('full_page_writes') = 'on' AND current_setting('transaction_read_only') = 'off'").Scan(&durable); err != nil || !durable {
		return unknown(errors.Join(persistence.ErrInvalid, err))
	}
	var rows int64
	if expected == (persistence.Identity{}) {
		tag, err := tx.Exec(ctx, "INSERT INTO public.bibliomatics_generation_v1(scope, revision, config, digest, payload) VALUES($1,$2,$3,$4,$5)", s.scope, revisionBytes(next.Identity.Revision), next.Identity.Config, next.Identity.Digest, next.Bytes)
		if err != nil {
			return unknown(err)
		}
		rows = tag.RowsAffected()
	} else {
		tag, err := tx.Exec(ctx, "UPDATE public.bibliomatics_generation_v1 SET revision=$2, config=$3, digest=$4, payload=$5 WHERE scope=$1 AND revision=$6 AND config=$7 AND digest=$8", s.scope, revisionBytes(next.Identity.Revision), next.Identity.Config, next.Identity.Digest, next.Bytes, revisionBytes(expected.Revision), expected.Config, expected.Digest)
		if err != nil {
			return unknown(err)
		}
		rows = tag.RowsAffected()
	}
	if rows != 1 {
		return unknown(persistence.ErrConflict)
	}
	if s.testHook != nil {
		if err := s.testHook("before-commit"); err != nil {
			return unknown(err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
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
	if s.conn == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err := s.conn.Close(ctx)
	s.conn = nil
	return err
}

// verifyRestrictedRole checks minimum direct deployment prerequisites. It is
// not a proof of database-wide privilege isolation: administrators, grants,
// triggers, role memberships and the wider deployment remain trusted inputs.
// ConnectRestricted enforces this diagnostic, but the storage-only Connect
// prototype still accepts a disposable admin role. Runtime owner binding is separate.
func verifyRestrictedRole(ctx context.Context, q queryer) error {
	var acceptable bool
	err := q.QueryRow(ctx, `SELECT
		current_user = session_user
		AND NOT (r.rolsuper OR r.rolcreatedb OR r.rolcreaterole OR r.rolreplication OR r.rolbypassrls)
		AND NOT pg_has_role(c.relowner, 'MEMBER')
		AND NOT has_schema_privilege(n.oid, 'CREATE')
		AND has_table_privilege(c.oid, 'SELECT')
		AND has_table_privilege(c.oid, 'INSERT')
		AND has_table_privilege(c.oid, 'UPDATE')
		AND NOT has_table_privilege(c.oid, 'DELETE')
		AND NOT has_table_privilege(c.oid, 'TRUNCATE')
		AND NOT has_table_privilege(c.oid, 'TRIGGER')
		FROM pg_catalog.pg_roles r
		JOIN pg_catalog.pg_namespace n ON n.nspname='public'
		JOIN pg_catalog.pg_class c ON c.relnamespace=n.oid AND c.relname='bibliomatics_generation_v1'
		WHERE r.rolname=current_user`).Scan(&acceptable)
	if err != nil || !acceptable {
		return errors.Join(persistence.ErrInvalid, err)
	}
	return nil
}

func verifyRestrictedConnection(ctx context.Context, q queryer) error {
	var encrypted bool
	if err := q.QueryRow(ctx, "SELECT ssl FROM pg_catalog.pg_stat_ssl WHERE pid=pg_backend_pid()").Scan(&encrypted); err != nil || !encrypted {
		return errors.Join(persistence.ErrInvalid, err)
	}
	return verifyRestrictedRole(ctx, q)
}
