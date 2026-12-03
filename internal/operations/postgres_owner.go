package operations

import (
	"context"
	"encoding/hex"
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
