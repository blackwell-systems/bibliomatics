//go:build linux

// A separate experimental foreground operator; the default binary never
// imports PostgreSQL or its dependencies.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"regexp"

	"github.com/blackwell-systems/bibliomatics/internal/operations"
	"github.com/blackwell-systems/bibliomatics/internal/operatorcli"
	"github.com/blackwell-systems/bibliomatics/internal/persistence"
	"github.com/blackwell-systems/bibliomatics/storage/postgres"
	"github.com/jackc/pgx/v5"
)

var deploymentPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)
var scopePattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}$`)

// Only a trusted local launcher supplies these settings. The explicit
// deployment ID is an operator-reviewed identifier, not a server attestation.
// Never emit connection strings or database error details to the CLI.
func load() (string, operations.LocalStateProviderFactory, error) {
	deployment, factory, _, err := loadMigration()
	return deployment, factory, err
}

func loadMigration() (string, operations.LocalStateProviderFactory, operations.PostgresMigrationSeeder, error) {
	dsn := os.Getenv("BIBLIOMATICS_POSTGRES_DSN")
	scope := os.Getenv("BIBLIOMATICS_POSTGRES_SCOPE")
	deployment := os.Getenv("BIBLIOMATICS_POSTGRES_DEPLOYMENT")
	if len(dsn) > 8192 || !scopePattern.MatchString(scope) || !deploymentPattern.MatchString(deployment) {
		return "", nil, nil, operations.ErrInvalid
	}
	u, err := url.Parse(dsn)
	if err != nil || u.Scheme != "postgres" || u.Hostname() == "" || u.User == nil || u.User.Username() == "" || u.Path == "" || u.Path == "/" || u.Fragment != "" {
		return "", nil, nil, operations.ErrInvalid
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil || query.Get("sslmode") != "verify-full" || query.Get("sslrootcert") == "" {
		return "", nil, nil, operations.ErrInvalid
	}
	for key, values := range query {
		if len(values) != 1 || (key != "sslmode" && key != "sslrootcert" && key != "connect_timeout") {
			return "", nil, nil, operations.ErrInvalid
		}
	}
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil || cfg.TLSConfig == nil || cfg.TLSConfig.InsecureSkipVerify || cfg.TLSConfig.ServerName == "" || len(cfg.Fallbacks) != 0 {
		return "", nil, nil, operations.ErrInvalid
	}
	raw, err := json.Marshal([]string{"bibliomatics-postgres-launcher-v1", deployment, cfg.Host, fmt.Sprint(cfg.Port), cfg.Database, cfg.User, scope, cfg.TLSConfig.ServerName})
	if err != nil {
		return "", nil, nil, operations.ErrInvalid
	}
	sum := sha256.Sum256(raw)
	factory := func(ctx context.Context, _ string, create bool) (persistence.Session, error) {
		session, err := postgres.ConnectRestricted(ctx, cfg, scope, create)
		if err != nil {
			return nil, operations.ErrDenied
		}
		return redactedSession{session: session}, nil
	}
	seed := func(ctx context.Context, _ string, g persistence.Generation) error {
		return redact(postgres.SeedRestrictedMigration(ctx, cfg, scope, g))
	}
	return hex.EncodeToString(sum[:]), factory, seed, nil
}

// Connection/SQL details can include deployment information. Preserve the
// session outcome and absence sentinel without exposing raw driver errors.
type redactedSession struct {
	session *postgres.Session
}

func (s redactedSession) Load(ctx context.Context) (persistence.Generation, error) {
	g, err := s.session.Load(ctx)
	return g, redact(err)
}

func (s redactedSession) CompareAndCommit(ctx context.Context, expected persistence.Identity, next persistence.Generation) (persistence.Outcome, error) {
	out, err := s.session.CompareAndCommit(ctx, expected, next)
	return out, redact(err)
}

func (s redactedSession) Close() error { return redact(s.session.Close()) }

func redact(err error) error {
	if err == nil {
		return nil
	}
	for _, known := range []error{persistence.ErrAbsent, persistence.ErrInvalid, persistence.ErrConflict, persistence.ErrUnknown, persistence.ErrClosed} {
		if errors.Is(err, known) {
			return known
		}
	}
	return operations.ErrQuarantined
}

func run(args []string, out, errOut io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(errOut, "Usage: bibliomatics-postgres <jobs|migrate> [options]")
		return 2
	}
	switch args[0] {
	case "help", "-h", "--help":
		return operatorcli.RunPostgres([]string{"--help"}, out, errOut, load)
	case "jobs":
		return operatorcli.RunPostgres(args[1:], out, errOut, load)
	case "migrate":
		return operatorcli.RunRemoteMigration(args[1:], out, errOut, "postgres", migrate)
	default:
		fmt.Fprintln(errOut, "bibliomatics-postgres: only experimental jobs and offline migration are available")
		return 2
	}
}

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func migrate(ctx context.Context, source, destination operations.OperatorConfig, stage string, resume bool) error {
	deployment, factory, seed, err := loadMigration()
	if err != nil {
		return err
	}
	if resume {
		return operations.ResumeExperimentalPostgresActivation(ctx, source, destination, stage, deployment, factory)
	}
	return operations.MigrateExperimentalPostgres(ctx, source, destination, stage, deployment, seed, factory)
}
