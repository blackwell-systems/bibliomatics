package cloudstorage

import (
	"bytes"
	"context"
	"errors"

	"github.com/blackwell-systems/bibliomatics/internal/operations"
	"github.com/blackwell-systems/bibliomatics/internal/persistence"
)

// seedMigration accepts one validated historical generation only into a
// fresh preprovisioned scope. No retry, overwrite, or owner transfer.
func seedMigration(ctx context.Context, objects *BudgetedObjects, pointers *Pointers, g persistence.Generation) error {
	if objects == nil || pointers == nil || objects.pointer != pointers || g.Validate() != nil {
		return persistence.ErrInvalid
	}
	usage, err := objects.Usage(ctx)
	if err != nil || usage.ChargedBytes != 0 || usage.ChargedObjects != 0 {
		return errors.Join(persistence.ErrConflict, err)
	}
	if _, err := pointers.Load(ctx); !errors.Is(err, persistence.ErrAbsent) {
		return errors.Join(persistence.ErrConflict, err)
	}
	ref := persistence.ObjectRef{Key: pointers.scope + "/generations/" + g.Identity.Digest, Digest: g.Identity.Digest, Size: int64(len(g.Bytes))}
	out, err := objects.PutAbsent(ctx, ref.Key, g.Bytes, ref.Digest)
	if out != persistence.Committed || err != nil {
		return errors.Join(persistence.ErrUnknown, err)
	}
	raw, err := objects.Read(ctx, ref.Key, ref.Size+1)
	if err != nil || !bytes.Equal(raw, g.Bytes) {
		return errors.Join(persistence.ErrUnknown, err)
	}
	out, err = pointers.replace(ctx, persistence.Identity{}, persistence.GenerationPointer{Identity:g.Identity, Payload:ref}, true)
	if out != persistence.Committed || err != nil {
		return errors.Join(persistence.ErrUnknown, err)
	}
	got, err := persistence.LoadGenerationPointer(ctx, objects, pointers, pointers.scope)
	if err != nil || got.Identity != g.Identity || !bytes.Equal(got.Bytes, g.Bytes) {
		return errors.Join(persistence.ErrUnknown, err)
	}
	return nil
}

// MigrateFilesystem is a trusted local operator seam for the local-result
// profile only. The new destination must be stage+".aws".
func (m *LocalManager) MigrateFilesystem(ctx context.Context, source, destination operations.OperatorConfig, stage string) error {
	if m == nil || m.results != nil {
		return operations.ErrDenied
	}
	seed := func(ctx context.Context, _ string, g persistence.Generation) error {
		return seedMigration(ctx, m.objects, m.pointers, g)
	}
	return operations.MigrateExperimentalAWS(ctx, source, destination, stage, m.deployment, seed, m.factory)
}

func (m *LocalManager) ResumeFilesystemActivation(ctx context.Context, source,destination operations.OperatorConfig,stage string)error {
	if m==nil||m.results!=nil{return operations.ErrDenied}
	return operations.ResumeExperimentalAWSActivation(ctx,source,destination,stage,m.deployment,m.factory)
}
