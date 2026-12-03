package operations

import (
	"context"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
)

// InitExperimentalPostgresProvider binds remote state to one trusted local
// Docker runtime owner. deployment is a reviewed, non-secret SHA-256
// identity of the database deployment and scope. No CLI or remote selection.
// The factory must connect to that exact deployment/scope, with verified TLS.
func InitExperimentalPostgresProvider(ctx context.Context, c OperatorConfig, deployment string, factory LocalStateProviderFactory) (StoreInfo, error) {
	if !postgresDeploymentValid(deployment) || factory == nil {
		return StoreInfo{}, ErrInvalid
	}
	c.postgresBinding = deployment
	return initOperatorWithProvider(ctx, c, factory)
}

func OpenExperimentalPostgresProvider(ctx context.Context, c OperatorConfig, deployment string, factory LocalStateProviderFactory) (*OperatorSession, error) {
	if !postgresDeploymentValid(deployment) || factory == nil {
		return nil, ErrInvalid
	}
	c.postgresBinding = deployment
	return openOperatorWithProvider(ctx, c, factory)
}

func postgresDeploymentValid(s string) bool {
	raw, err := hex.DecodeString(s)
	return err == nil && len(raw) == 32 && hex.EncodeToString(raw) == s
}

// The marker is written once, before opening a database session. Its absence
// or mismatch is a recovery error, never a reason to recreate the store.
const postgresOwnerMarker = "owner.binding"

func writePostgresOwnerMarker(dir, binding string) error {
	if !postgresDeploymentValid(binding) {
		return ErrInvalid
	}
	f, err := os.OpenFile(filepath.Join(dir, postgresOwnerMarker), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	raw := binding + "\n"
	n, err := io.WriteString(f, raw)
	if err == nil && n != len(raw) {
		err = io.ErrShortWrite
	}
	if err == nil {
		err = f.Sync()
	}
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	return syncDirectory(dir)
}

func (s *durableStore) verifyPostgresOwner() error {
	bound, err := bindPostgresLocalOwner(s.dir, s.lock, s.postgresDeployment)
	if err != nil || bound != s.cfg.PostgresBinding {
		return errors.Join(ErrDenied, err)
	}
	dir := filepath.Join(s.dir, postgresProviderDirectory)
	st, err := os.Lstat(dir)
	if err != nil || !privateDirectory(st) {
		return ErrDenied
	}
	marker, err := readPrivateBounded(filepath.Join(dir, postgresOwnerMarker), 65)
	if err != nil || string(marker) != bound+"\n" {
		return errors.Join(ErrDenied, err)
	}
	return nil
}
