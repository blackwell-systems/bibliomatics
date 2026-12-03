// Package cloudstorage contains experimental, storage-only AWS transports.
// Clients and fixed identities are supplied by a trusted launcher. These
// transports grant no authority to acquire or transfer runtime ownership.
package cloudstorage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	dtypes "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	stypes "github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/blackwell-systems/bibliomatics/internal/persistence"
)

var (
	scopePattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}$`)
	accountPattern = regexp.MustCompile(`^[0-9]{12}$`)
	digestPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)
	jobPattern = regexp.MustCompile(`^[a-f0-9]{32}$`)
)

type S3API interface {
	PutObject(context.Context, *s3.PutObjectInput, ...func(*s3.Options)) (*s3.PutObjectOutput, error)
	GetObject(context.Context, *s3.GetObjectInput, ...func(*s3.Options)) (*s3.GetObjectOutput, error)
}

type Objects struct {
	client S3API
	bucket string
	account string
	scope string
}

var _ persistence.ObjectIO = (*Objects)(nil)

func NewObjects(client S3API, bucket, account, scope string) (*Objects, error) {
	if client == nil || bucket == "" || !accountPattern.MatchString(account) || !scopePattern.MatchString(scope) {
		return nil, persistence.ErrInvalid
	}
	return &Objects{client: client, bucket: bucket, account: account, scope: scope}, nil
}

func (o *Objects) validKey(key string) bool {
	if suffix, ok := strings.CutPrefix(key, o.scope+"/results/"); ok {
		return jobPattern.MatchString(suffix)
	}
	if suffix, ok := strings.CutPrefix(key, o.scope+"/generations/"); ok {
		return digestPattern.MatchString(suffix)
	}
	return false
}

func errorCode(err error) string {
	var api interface{ ErrorCode() string }
	if errors.As(err, &api) {
		return api.ErrorCode()
	}
	return ""
}

func (o *Objects) PutAbsent(ctx context.Context, key string, raw []byte, digest string) (persistence.Outcome, error) {
	sum := sha256.Sum256(raw)
	if !o.validKey(key) || len(raw) == 0 || len(raw) > persistence.MaxArtifactBytes || hex.EncodeToString(sum[:]) != digest {
		return persistence.Refused, persistence.ErrInvalid
	}
	if strings.HasPrefix(key, o.scope+"/generations/") && key != o.scope+"/generations/"+digest {
		return persistence.Refused, persistence.ErrInvalid
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return persistence.Refused, err
	}
	_, err := o.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(o.bucket), Key: aws.String(key), ExpectedBucketOwner: aws.String(o.account),
		Body: bytes.NewReader(raw), ContentLength: aws.Int64(int64(len(raw))), IfNoneMatch: aws.String("*"),
		ChecksumAlgorithm: stypes.ChecksumAlgorithmSha256, ChecksumSHA256: aws.String(base64.StdEncoding.EncodeToString(sum[:])),
	}, func(opt *s3.Options) { opt.Retryer = aws.NopRetryer{} })
	if err != nil {
		if errorCode(err) == "PreconditionFailed" {
			return persistence.Refused, errors.Join(persistence.ErrConflict, err)
		}
		return persistence.Unknown, errors.Join(persistence.ErrUnknown, err)
	}
	return persistence.Committed, nil
}

func (o *Objects) Read(ctx context.Context, key string, limit int64) ([]byte, error) {
	if !o.validKey(key) || limit < 1 || limit > persistence.MaxArtifactBytes+1 {
		return nil, persistence.ErrInvalid
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	out, err := o.client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(o.bucket), Key: aws.String(key), ExpectedBucketOwner: aws.String(o.account),
		ChecksumMode: stypes.ChecksumModeEnabled,
	})
	if err != nil {
		if errorCode(err) == "NoSuchKey" {
			return nil, persistence.ErrAbsent
		}
		return nil, err
	}
	if out == nil || out.Body == nil {
		return nil, persistence.ErrInvalid
	}
	defer out.Body.Close()
	if out.ContentLength == nil || *out.ContentLength <= 0 || *out.ContentLength > limit {
		return nil, persistence.ErrInvalid
	}
	raw, err := io.ReadAll(io.LimitReader(out.Body, limit+1))
	if err != nil || int64(len(raw)) != *out.ContentLength || int64(len(raw)) > limit {
		return nil, errors.Join(persistence.ErrInvalid, err)
	}
	return raw, nil
}

type DynamoAPI interface {
	GetItem(context.Context, *dynamodb.GetItemInput, ...func(*dynamodb.Options)) (*dynamodb.GetItemOutput, error)
	UpdateItem(context.Context, *dynamodb.UpdateItemInput, ...func(*dynamodb.Options)) (*dynamodb.UpdateItemOutput, error)
}

// Pointers requires a separately provisioned row containing scope and an
// immutable owner token. The token is not a lease or runtime fencing proof.
// No API here creates, deletes, expires, or transfers an owner.
type Pointers struct {
	client DynamoAPI
	table string
	scope string
	owner string
}

var _ persistence.PointerIO = (*Pointers)(nil)

func NewPointers(client DynamoAPI, table, scope, owner string) (*Pointers, error) {
	if client == nil || table == "" || !scopePattern.MatchString(scope) || !digestPattern.MatchString(owner) {
		return nil, persistence.ErrInvalid
	}
	return &Pointers{client: client, table: table, scope: scope, owner: owner}, nil
}

func str(v string) dtypes.AttributeValue { return &dtypes.AttributeValueMemberS{Value: v} }
func number(v uint64) dtypes.AttributeValue { return &dtypes.AttributeValueMemberN{Value: strconv.FormatUint(v, 10)} }

func (p *Pointers) key() map[string]dtypes.AttributeValue {
	return map[string]dtypes.AttributeValue{"scope": str(p.scope)}
}

func field(item map[string]dtypes.AttributeValue, key string) string {
	v, _ := item[key].(*dtypes.AttributeValueMemberS)
	if v == nil {
		return ""
	}
	return v.Value
}

func numeric(item map[string]dtypes.AttributeValue, key string) (uint64, error) {
	v, _ := item[key].(*dtypes.AttributeValueMemberN)
	if v == nil {
		return 0, persistence.ErrInvalid
	}
	n, err := strconv.ParseUint(v.Value, 10, 64)
	if err != nil || strconv.FormatUint(n, 10) != v.Value {
		return 0, persistence.ErrInvalid
	}
	return n, nil
}

func (p *Pointers) valid(next persistence.GenerationPointer) bool {
	return next.Identity.Revision != 0 && digestPattern.MatchString(next.Identity.Config) &&
		digestPattern.MatchString(next.Identity.Digest) && next.Payload.Digest == next.Identity.Digest &&
		next.Payload.Key == p.scope+"/generations/"+next.Identity.Digest &&
		next.Payload.Size > 0 && next.Payload.Size <= persistence.MaxGenerationBytes
}

func (p *Pointers) Load(ctx context.Context) (persistence.GenerationPointer, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	out, err := p.client.GetItem(ctx, &dynamodb.GetItemInput{
		TableName: aws.String(p.table), Key: p.key(), ConsistentRead: aws.Bool(true),
	})
	if err != nil {
		return persistence.GenerationPointer{}, err
	}
	if out == nil || field(out.Item, "scope") != p.scope || field(out.Item, "owner") != p.owner {
		return persistence.GenerationPointer{}, persistence.ErrConflict
	}
	if _, ok := out.Item["revision"]; !ok {
		for _, key := range []string{"config", "digest", "payload_key", "payload_size"} {
			if _, exists := out.Item[key]; exists {
				return persistence.GenerationPointer{}, persistence.ErrInvalid
			}
		}
		return persistence.GenerationPointer{}, persistence.ErrAbsent
	}
	revision, err := numeric(out.Item, "revision")
	if err != nil {
		return persistence.GenerationPointer{}, err
	}
	size, err := numeric(out.Item, "payload_size")
	if err != nil || size > persistence.MaxGenerationBytes {
		return persistence.GenerationPointer{}, persistence.ErrInvalid
	}
	next := persistence.GenerationPointer{
		Identity: persistence.Identity{Revision: revision, Config: field(out.Item, "config"), Digest: field(out.Item, "digest")},
		Payload: persistence.ObjectRef{Key: field(out.Item, "payload_key"), Size: int64(size), Digest: field(out.Item, "digest")},
	}
	if !p.valid(next) {
		return persistence.GenerationPointer{}, persistence.ErrInvalid
	}
	return next, nil
}

func (p *Pointers) Replace(ctx context.Context, expected persistence.Identity, next persistence.GenerationPointer) (persistence.Outcome, error) {
	return p.replace(ctx, expected, next, false)
}

func (p *Pointers) replace(ctx context.Context, expected persistence.Identity, next persistence.GenerationPointer, importing bool) (persistence.Outcome, error) {
	if !p.valid(next) || (importing && expected != (persistence.Identity{})) {
		return persistence.Refused, persistence.ErrInvalid
	}
	names := map[string]string{"#o":"owner", "#r":"revision", "#c":"config", "#d":"digest", "#k":"payload_key", "#s":"payload_size"}
	values := map[string]dtypes.AttributeValue{
		":owner": str(p.owner), ":r": number(next.Identity.Revision), ":c": str(next.Identity.Config),
		":d": str(next.Identity.Digest), ":k": str(next.Payload.Key), ":s": number(uint64(next.Payload.Size)),
	}
	condition := "#o = :owner"
	if expected == (persistence.Identity{}) {
		if !importing && next.Identity.Revision != 1 {
			return persistence.Refused, persistence.ErrConflict
		}
		condition += " AND attribute_not_exists(#r) AND attribute_not_exists(#c) AND attribute_not_exists(#d) AND attribute_not_exists(#k) AND attribute_not_exists(#s)"
	} else {
		if expected.Revision == 0 || expected.Revision == ^uint64(0) || next.Identity.Revision != expected.Revision+1 ||
			!digestPattern.MatchString(expected.Config) || !digestPattern.MatchString(expected.Digest) || next.Identity.Config != expected.Config {
			return persistence.Refused, persistence.ErrConflict
		}
		condition += " AND #r = :oldr AND #c = :oldc AND #d = :oldd"
		values[":oldr"], values[":oldc"], values[":oldd"] = number(expected.Revision), str(expected.Config), str(expected.Digest)
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return persistence.Refused, err
	}
	_, err := p.client.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(p.table), Key: p.key(), ConditionExpression: aws.String(condition),
		UpdateExpression: aws.String("SET #r = :r, #c = :c, #d = :d, #k = :k, #s = :s"),
		ExpressionAttributeNames: names, ExpressionAttributeValues: values,
	}, func(opt *dynamodb.Options) { opt.Retryer = aws.NopRetryer{} })
	if err != nil {
		if errorCode(err) == "ConditionalCheckFailedException" {
			return persistence.Refused, errors.Join(persistence.ErrConflict, err)
		}
		return persistence.Unknown, errors.Join(persistence.ErrUnknown, err)
	}
	return persistence.Committed, nil
}
