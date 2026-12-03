package cloudstorage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	dtypes "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/blackwell-systems/bibliomatics/internal/persistence"
)

// BudgetedObjects charges every attempted immutable write before contacting
// S3. Charges are cumulative, even for refusals, unknown writes and orphans.
// There is no automatic refund or garbage collection. A trusted operator
// provisions fixed limits and zero counters on the same scope/owner row.
// This is a logical write budget, not a provider bill or physical quota.
type BudgetedObjects struct {
	objects *Objects
	pointer *Pointers
	bytes   uint64
	count   uint64
}

var _ persistence.ObjectIO = (*BudgetedObjects)(nil)

func NewBudgetedObjects(objects *Objects, pointer *Pointers, bytes, count uint64) (*BudgetedObjects, error) {
	if objects == nil || pointer == nil || objects.scope != pointer.scope ||
		bytes == 0 || bytes > 1<<40 || count == 0 || count > 1<<20 {
		return nil, persistence.ErrInvalid
	}
	return &BudgetedObjects{objects: objects, pointer: pointer, bytes: bytes, count: count}, nil
}

// BudgetUsage is an authoritative snapshot of cumulative attempted writes.
// Charged values include possible orphans and refused writes, not actual S3 usage.
type BudgetUsage struct {
	LimitBytes, LimitObjects uint64
	ChargedBytes, ChargedObjects uint64
}

// Usage validates the provisioned budget and reads the counters without mutation.
// An exhausted but valid budget remains readable for offline reconciliation.
func (b *BudgetedObjects) Usage(ctx context.Context) (BudgetUsage, error) {
	p := b.pointer
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	out, err := p.client.GetItem(ctx, &dynamodb.GetItemInput{
		TableName: aws.String(p.table), Key: p.key(), ConsistentRead: aws.Bool(true),
	})
	if err != nil {
		return BudgetUsage{}, err
	}
	if out == nil || field(out.Item, "scope") != p.scope || field(out.Item, "owner") != p.owner {
		return BudgetUsage{}, persistence.ErrConflict
	}
	lb, e1 := numeric(out.Item, "budget_bytes")
	lc, e2 := numeric(out.Item, "budget_objects")
	cb, e3 := numeric(out.Item, "charged_bytes")
	cc, e4 := numeric(out.Item, "charged_objects")
	if err := errors.Join(e1, e2, e3, e4); err != nil {
		return BudgetUsage{}, err
	}
	if lb != b.bytes || lc != b.count || cb > lb || cc > lc || (cb == 0) != (cc == 0) || cb < cc {
		return BudgetUsage{}, persistence.ErrInvalid
	}
	return BudgetUsage{LimitBytes: lb, LimitObjects: lc, ChargedBytes: cb, ChargedObjects: cc}, nil
}

func (b *BudgetedObjects) reserve(ctx context.Context, size uint64) (persistence.Outcome, error) {
	if size == 0 || size > b.bytes {
		return persistence.Refused, persistence.ErrConflict
	}
	if err := ctx.Err(); err != nil {
		return persistence.Refused, err
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	p := b.pointer
	_, err := p.client.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(p.table), Key: p.key(),
		ConditionExpression: aws.String("#o = :owner AND #lb = :limitb AND #lc = :limitc AND #cb >= :zero AND #cc >= :zero AND #cb <= :remainingb AND #cc <= :remainingc"),
		UpdateExpression:    aws.String("SET #cb = #cb + :size, #cc = #cc + :one"),
		ExpressionAttributeNames: map[string]string{
			"#o": "owner", "#lb": "budget_bytes", "#lc": "budget_objects", "#cb": "charged_bytes", "#cc": "charged_objects",
		},
		ExpressionAttributeValues: map[string]dtypes.AttributeValue{
			":owner": str(p.owner), ":limitb": number(b.bytes), ":limitc": number(b.count),
			":zero": number(0), ":remainingb": number(b.bytes - size), ":remainingc": number(b.count - 1),
			":size": number(size), ":one": number(1),
		},
	}, func(opt *dynamodb.Options) { opt.Retryer = aws.NopRetryer{} })
	if err != nil {
		if errorCode(err) == "ConditionalCheckFailedException" {
			return persistence.Refused, errors.Join(persistence.ErrConflict, err)
		}
		return persistence.Unknown, errors.Join(persistence.ErrUnknown, err)
	}
	return persistence.Committed, nil
}

func (b *BudgetedObjects) PutAbsent(ctx context.Context, key string, raw []byte, digest string) (persistence.Outcome, error) {
	sum := sha256.Sum256(raw)
	if !b.objects.validKey(key) || len(raw) == 0 || len(raw) > persistence.MaxArtifactBytes ||
		hex.EncodeToString(sum[:]) != digest {
		return persistence.Refused, persistence.ErrInvalid
	}
	if strings.HasPrefix(key, b.objects.scope+"/generations/") && key != b.objects.scope+"/generations/"+digest {
		return persistence.Refused, persistence.ErrInvalid
	}
	out, err := b.reserve(ctx, uint64(len(raw)))
	if out != persistence.Committed || err != nil {
		return out, err
	}
	return b.objects.PutAbsent(ctx, key, raw, digest)
}

func (b *BudgetedObjects) Read(ctx context.Context, key string, limit int64) ([]byte, error) {
	return b.objects.Read(ctx, key, limit)
}
