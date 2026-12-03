package operations

import (
	"errors"

	"github.com/blackwell-systems/bibliomatics/internal/persistence"
)

// providerGeneration exports only the existing canonical bytes and their
// exact identity. The provider never interprets a ledger or authorizes jobs.
func providerGeneration(raw []byte) (persistence.Generation, error) {
	id, err := identifyGeneration(raw)
	if err != nil {
		return persistence.Generation{}, err
	}
	return persistence.NewGeneration(id.revision, id.config, raw)
}

// restoreProviderGeneration checks provider metadata against the decoded
// canonical envelope and restores the ledger using the core's existing
// configuration and transition invariants. A matching payload digest alone
// is insufficient: the separately stored revision and config must agree.
func restoreProviderGeneration(cfg Config, g persistence.Generation) (*Ledger, uint64, error) {
	if err := g.Validate(); err != nil {
		return nil, 0, errors.Join(ErrInvalid, err)
	}
	state, err := decodeState(g.Bytes)
	if err != nil {
		return nil, 0, err
	}
	if state.Revision != g.Identity.Revision || state.ConfigSHA256 != g.Identity.Config {
		return nil, 0, ErrInvalid
	}
	ledger, err := restoreLedger(cfg, state)
	if err != nil {
		return nil, 0, err
	}
	return ledger, state.Revision, nil
}
