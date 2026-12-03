package cloudstorage

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	dtypes "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/blackwell-systems/bibliomatics/internal/persistence"
)

type apiError string
func (e apiError) Error() string { return string(e) }
func (e apiError) ErrorCode() string { return string(e) }

type s3Fixture struct {
	put *s3.PutObjectInput
	get *s3.GetObjectInput
	raw []byte
	err error
}

func (f *s3Fixture) PutObject(_ context.Context, in *s3.PutObjectInput, options ...func(*s3.Options)) (*s3.PutObjectOutput, error) {
	f.put = in
	var opts s3.Options
	for _, option := range options {
		option(&opts)
	}
	if opts.Retryer == nil || opts.Retryer.MaxAttempts() != 1 {
		return nil, errors.New("mutation retry not disabled")
	}
	if f.err != nil {
		return nil, f.err
	}
	raw, err := io.ReadAll(in.Body)
	f.raw = raw
	return &s3.PutObjectOutput{}, err
}
func (f *s3Fixture) GetObject(_ context.Context, in *s3.GetObjectInput, _ ...func(*s3.Options)) (*s3.GetObjectOutput, error) {
	f.get = in
	return &s3.GetObjectOutput{Body: io.NopCloser(bytes.NewReader(f.raw)), ContentLength: aws.Int64(int64(len(f.raw)))}, nil
}

func TestS3ConditionalPublication(t *testing.T) {
	ctx := context.Background()
	f := &s3Fixture{}
	o, err := NewObjects(f, "fixture-bucket", "123456789012", "fixture")
	if err != nil {
		t.Fatal(err)
	}
	job := strings.Repeat("a", 32)
	ref, out, err := persistence.PublishArtifact(ctx, o, "fixture", job, []byte("result"))
	if out != persistence.Committed || err != nil || ref.Key != "fixture/results/"+job {
		t.Fatal(out, err)
	}
	if aws.ToString(f.put.IfNoneMatch) != "*" || aws.ToString(f.put.ExpectedBucketOwner) != "123456789012" || aws.ToString(f.get.ExpectedBucketOwner) != "123456789012" || aws.ToString(f.put.ChecksumSHA256) == "" {
		t.Fatal("missing native write/read precondition")
	}
	f.err = apiError("PreconditionFailed")
	if _, out, err := persistence.PublishArtifact(ctx, o, "fixture", job, []byte("result")); out != persistence.Refused || !errors.Is(err, persistence.ErrConflict) {
		t.Fatal(out, err)
	}
	f.err = context.DeadlineExceeded
	if _, out, err := persistence.PublishArtifact(ctx, o, "fixture", job, []byte("result")); out != persistence.Unknown || !errors.Is(err, persistence.ErrUnknown) {
		t.Fatal(out, err)
	}
	if _, err := o.Read(ctx, "other/results/"+job, 100); !errors.Is(err, persistence.ErrInvalid) {
		t.Fatal("foreign key accepted", err)
	}
}

type dynamoFixture struct {
	get *dynamodb.GetItemInput
	update *dynamodb.UpdateItemInput
	item map[string]dtypes.AttributeValue
	err error
}

func (f *dynamoFixture) GetItem(_ context.Context, in *dynamodb.GetItemInput, _ ...func(*dynamodb.Options)) (*dynamodb.GetItemOutput, error) {
	f.get = in
	return &dynamodb.GetItemOutput{Item: f.item}, nil
}

func (f *dynamoFixture) UpdateItem(_ context.Context, in *dynamodb.UpdateItemInput, options ...func(*dynamodb.Options)) (*dynamodb.UpdateItemOutput, error) {
	f.update = in
	var opts dynamodb.Options
	for _, option := range options {
		option(&opts)
	}
	if opts.Retryer == nil || opts.Retryer.MaxAttempts() != 1 {
		return nil, errors.New("mutation retry not disabled")
	}
	return &dynamodb.UpdateItemOutput{}, f.err
}

func TestDynamoPointerCondition(t *testing.T) {
	ctx := context.Background()
	owner, config, digest := strings.Repeat("a", 64), strings.Repeat("b", 64), strings.Repeat("c", 64)
	f := &dynamoFixture{item: map[string]dtypes.AttributeValue{"scope":str("fixture"), "owner":str(owner)}}
	p, err := NewPointers(f, "fixture-table", "fixture", owner)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Load(ctx); !errors.Is(err, persistence.ErrAbsent) || !aws.ToBool(f.get.ConsistentRead) {
		t.Fatal("initial read not authoritative", err)
	}
	next := persistence.GenerationPointer{Identity:persistence.Identity{Revision:1, Config:config, Digest:digest},
		Payload:persistence.ObjectRef{Key:"fixture/generations/"+digest, Size:8<<20, Digest:digest}}
	if out, err := p.Replace(ctx, persistence.Identity{}, next); out != persistence.Committed || err != nil {
		t.Fatal(out, err)
	}
	if !strings.Contains(aws.ToString(f.update.ConditionExpression), "#o = :owner") ||
		!strings.Contains(aws.ToString(f.update.ConditionExpression), "attribute_not_exists(#r)") {
		t.Fatal("missing owner or create-only predicate")
	}
	f.err = apiError("ConditionalCheckFailedException")
	if out, err := p.Replace(ctx, persistence.Identity{}, next); out != persistence.Refused || !errors.Is(err, persistence.ErrConflict) {
		t.Fatal(out, err)
	}
	f.err = context.DeadlineExceeded
	if out, err := p.Replace(ctx, persistence.Identity{}, next); out != persistence.Unknown || !errors.Is(err, persistence.ErrUnknown) {
		t.Fatal(out, err)
	}
	f.item["owner"] = str(strings.Repeat("f",64))
	if _, err := p.Load(ctx); !errors.Is(err, persistence.ErrConflict) {
		t.Fatal("foreign owner accepted", err)
	}
}
