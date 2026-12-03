package operations

import (
	"context"
	"errors"
	"os"
	"path/filepath"
)

// InitExperimentalAWSProvider and OpenExperimentalAWSProvider are private
// compiled-in manager seams. Only the reviewed AWS session may use them.
// Artifacts and scratch remain local; no distributed ownership is granted.
func InitExperimentalAWSProvider(ctx context.Context, c OperatorConfig, deployment string, factory LocalStateProviderFactory) (StoreInfo, error) {
	if !postgresDeploymentValid(deployment) || factory == nil {
		return StoreInfo{}, ErrInvalid
	}
	c.awsBinding = deployment
	return initOperatorWithProvider(ctx, c, factory)
}

func OpenExperimentalAWSProvider(ctx context.Context, c OperatorConfig, deployment string, factory LocalStateProviderFactory) (*OperatorSession, error) {
	if !postgresDeploymentValid(deployment) || factory == nil {
		return nil, ErrInvalid
	}
	c.awsBinding = deployment
	return openOperatorWithProvider(ctx, c, factory)
}

// These distinct entry points never convert an existing local-result store.
func InitExperimentalAWSRemoteResults(ctx context.Context, c OperatorConfig, deployment string, factory LocalStateProviderFactory) (StoreInfo, error) {
	if !postgresDeploymentValid(deployment) || factory == nil {
		return StoreInfo{}, ErrInvalid
	}
	c.awsBinding, c.awsRemoteResults = deployment, true
	return initOperatorWithProvider(ctx, c, factory)
}

func OpenExperimentalAWSRemoteResults(ctx context.Context, c OperatorConfig, deployment string, factory LocalStateProviderFactory) (*OperatorSession, error) {
	if !postgresDeploymentValid(deployment) || factory == nil {
		return nil, ErrInvalid
	}
	c.awsBinding, c.awsRemoteResults = deployment, true
	return openOperatorWithProvider(ctx, c, factory)
}

func (s *durableStore) attachAWSOwner(create bool) (string, error) {
	if s.cfg.Storage != nil || s.cfg.SQLiteBounded || s.cfg.MaxRunning != 1 || s.cfg.PostgresBinding != "" {
		return "", ErrDenied
	}
	for _, name := range []string{localProviderDirectory, postgresProviderDirectory, "state.json", "state.next"} {
		if _, err := os.Lstat(filepath.Join(s.dir, name)); !os.IsNotExist(err) {
			return "", ErrDenied
		}
	}
	// Reuse the local machine/path/inode binding algorithm, not the
	// PostgreSQL namespace or state identity.
	bound, err := bindPostgresLocalOwner(s.dir, s.lock, s.cfg.AWSBinding)
	if err != nil {
		return "", err
	}
	s.awsDeployment = s.cfg.AWSBinding
	s.cfg.AWSBinding = bound
	dir := filepath.Join(s.dir, awsProviderDirectory)
	if create {
		if err := os.Mkdir(dir, 0700); err != nil {
			return "", err
		}
		if err := writePostgresOwnerMarker(dir, bound); err != nil {
			return "", err
		}
		if err := syncDirectory(s.dir); err != nil {
			return "", err
		}
		if err := syncDirectory(filepath.Dir(s.dir)); err != nil {
			return "", err
		}
	}
	if err := s.verifyAWSOwner(); err != nil {
		return "", err
	}
	return dir, nil
}

func (s *durableStore) verifyAWSOwner() error {
	bound, err := bindPostgresLocalOwner(s.dir, s.lock, s.awsDeployment)
	if err != nil || bound != s.cfg.AWSBinding {
		return errors.Join(ErrDenied, err)
	}
	dir := filepath.Join(s.dir, awsProviderDirectory)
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
