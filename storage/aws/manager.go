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
// to the reviewed AWS deployment. No CLI, takeover,
// resource provisioning or runtime endpoint selection is exposed.
type LocalManager struct {
	objects *BudgetedObjects
	pointers *Pointers
	deployment string
	results *remoteResults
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

// NewRemoteResultManager selects a separate identity and immutable result
// profile. An existing local-result store cannot be reopened with it.
func NewRemoteResultManager(objects *BudgetedObjects, pointers *Pointers, region string) (*LocalManager,error) {
	m,err := NewLocalManager(objects,pointers,region)
	if err != nil { return nil,err }
	m.results,err = newRemoteResults(objects)
	if err != nil { return nil,err }
	digest := sha256.Sum256([]byte("bibliomatics-aws-remote-results-v1:"+m.deployment))
	m.deployment = hex.EncodeToString(digest[:])
	return m,nil
}

func (m *LocalManager) factory(ctx context.Context, _ string, create bool) (persistence.Session,error) {
	s,err:=OpenGenerationSession(ctx,m.objects,m.pointers,create)
	if err!=nil { return nil,err }
	if m.results!=nil { return &remoteResultSession{GenerationSession:s,results:m.results},nil }
	return s,nil
}

func (m *LocalManager) Init(ctx context.Context, c operations.OperatorConfig) (operations.StoreInfo,error) {
	if m.results!=nil { return operations.InitExperimentalAWSRemoteResults(ctx,c,m.deployment,m.factory) }
	return operations.InitExperimentalAWSProvider(ctx,c,m.deployment,m.factory)
}

func (m *LocalManager) Open(ctx context.Context, c operations.OperatorConfig) (*operations.OperatorSession,error) {
	if m.results!=nil { return operations.OpenExperimentalAWSRemoteResults(ctx,c,m.deployment,m.factory) }
	return operations.OpenExperimentalAWSProvider(ctx,c,m.deployment,m.factory)
}
