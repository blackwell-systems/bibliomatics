package cloudstorage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"

	"github.com/blackwell-systems/bibliomatics/internal/operations"
	"github.com/blackwell-systems/bibliomatics/internal/persistence"
)

// LocalManager connects remote generations to a single private local
// Docker owner. Clients are trusted, independently configured and fixed
// to the reviewed AWS deployment. No cloud artifacts, CLI, takeover,
// resource provisioning or runtime endpoint selection is exposed.
type LocalManager struct {
	objects *BudgetedObjects
	pointers *Pointers
	deployment string
}

func NewLocalManager(objects *BudgetedObjects, pointers *Pointers, region string) (*LocalManager, error) {
	if objects == nil || pointers == nil || objects.pointer != pointers ||
		region == "" || !strings.HasPrefix(pointers.table, "arn:aws:dynamodb:"+region+":"+objects.objects.account+":table/") {
		return nil, persistence.ErrInvalid
	}
	raw, err := json.Marshal(struct {
		Version int
		Region, Account, Table, Bucket, Scope, Owner string
		Bytes, Count uint64
	}{1, region, objects.objects.account, pointers.table, objects.objects.bucket, pointers.scope, pointers.owner, objects.bytes, objects.count})
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256(raw)
	return &LocalManager{objects:objects, pointers:pointers, deployment:hex.EncodeToString(digest[:])},nil
}

func (m *LocalManager) factory(ctx context.Context, _ string, create bool) (persistence.Session,error) {
	return OpenGenerationSession(ctx,m.objects,m.pointers,create)
}

func (m *LocalManager) Init(ctx context.Context, c operations.OperatorConfig) (operations.StoreInfo,error) {
	return operations.InitExperimentalAWSProvider(ctx,c,m.deployment,m.factory)
}

func (m *LocalManager) Open(ctx context.Context, c operations.OperatorConfig) (*operations.OperatorSession,error) {
	return operations.OpenExperimentalAWSProvider(ctx,c,m.deployment,m.factory)
}
