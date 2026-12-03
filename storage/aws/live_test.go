package cloudstorage

import (
	"bytes"
	"context"
	"errors"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/blackwell-systems/bibliomatics/internal/persistence"
)

// No provisioning or cleanup. A trusted operator must independently
// provision an empty disposable scope/owner row and a restricted role.
// Never enable this against a populated store or a production prefix.
func TestLiveAWSConditionalProtocol(t *testing.T) {
	if os.Getenv("BIBLIOMATICS_AWS_LIVE_ACCEPTANCE") != "disposable-only" {
		t.Skip("explicit disposable AWS fixture authorization required")
	}
	region := os.Getenv("AWS_REGION")
	account := os.Getenv("BIBLIOMATICS_AWS_ACCOUNT")
	bucket := os.Getenv("BIBLIOMATICS_AWS_BUCKET")
	table := os.Getenv("BIBLIOMATICS_AWS_TABLE_ARN")
	scope := os.Getenv("BIBLIOMATICS_AWS_SCOPE")
	owner := os.Getenv("BIBLIOMATICS_AWS_OWNER")
	if !regexp.MustCompile(`^[a-z]{2}(-[a-z0-9]+)+-[0-9]+$`).MatchString(region) ||
		!accountPattern.MatchString(account) || !strings.HasPrefix(scope, "bibliomatics-fixture-") ||
		!strings.HasPrefix(table, "arn:aws:dynamodb:"+region+":"+account+":table/") ||
		!regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$`).MatchString(bucket) {
		t.Fatal("explicit region/account/disposable scope/bucket/table ARN required")
	}
	access, secret, token := os.Getenv("AWS_ACCESS_KEY_ID"), os.Getenv("AWS_SECRET_ACCESS_KEY"), os.Getenv("AWS_SESSION_TOKEN")
	if access == "" || secret == "" || token == "" {
		t.Fatal("short-lived restricted session credentials required")
	}
	cfg := aws.Config{Region: region, Credentials: aws.CredentialsProviderFunc(func(context.Context) (aws.Credentials, error) {
		return aws.Credentials{AccessKeyID: access, SecretAccessKey: secret, SessionToken: token, Source: "explicit disposable acceptance"}, nil
	})}
	objects, err := NewObjects(s3.NewFromConfig(cfg), bucket, account, scope)
	if err != nil {
		t.Fatal("invalid object configuration")
	}
	pointers, err := NewPointers(dynamodb.NewFromConfig(cfg), table, scope, owner)
	if err != nil {
		t.Fatal("invalid pointer configuration")
	}
	const limitBytes uint64 = 16 << 20
	const limitObjects uint64 = 4
	bounded, err := NewBudgetedObjects(objects, pointers, limitBytes, limitObjects)
	if err != nil {
		t.Fatal("invalid budget configuration")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	if _, err := pointers.Load(ctx); !errors.Is(err, persistence.ErrAbsent) {
		t.Fatal("fixture must contain an empty preprovisioned owner row")
	}
	usage, err := bounded.Usage(ctx)
	if err != nil || usage.ChargedBytes != 0 || usage.ChargedObjects != 0 {
		t.Fatal("fixture must have exact limits and zero initial charges")
	}
	session, err := OpenGenerationSession(ctx, bounded, pointers, true)
	if err != nil {
		t.Fatal("cannot open fresh bounded session")
	}
	defer session.Close()
	wrongOwner := strings.Repeat("f", 64)
	if owner == wrongOwner {
		wrongOwner = strings.Repeat("e", 64)
	}
	foreign, err := NewPointers(dynamodb.NewFromConfig(cfg), table, scope, wrongOwner)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := foreign.Load(ctx); !errors.Is(err, persistence.ErrConflict) {
		t.Fatal("wrong owner read accepted")
	}
	first, err := persistence.NewGeneration(1, strings.Repeat("a", 64), bytes.Repeat([]byte("x"), persistence.MaxGenerationBytes))
	if err != nil {
		t.Fatal(err)
	}
	if out, err := session.CompareAndCommit(ctx, persistence.Identity{}, first); out != persistence.Committed || err != nil {
		t.Fatalf("first native publication failed: outcome=%d", out)
	}
	got, err := session.Load(ctx)
	if err != nil || got.Identity != first.Identity || !bytes.Equal(got.Bytes, first.Bytes) {
		t.Fatal("maximum generation roundtrip failed")
	}
	// The requested artifact fits the protocol maximum, but exceeds the
	// remaining byte budget. The object-count budget still has room.
	before, err := bounded.Usage(ctx)
	if err != nil || before.ChargedBytes != uint64(len(first.Bytes)) || before.ChargedObjects != 1 {
		t.Fatal("first native charge mismatch")
	}
	if _, out, err := persistence.PublishArtifact(ctx, bounded, scope, strings.Repeat("c", 32), bytes.Repeat([]byte("z"), 9<<20)); out != persistence.Refused || !errors.Is(err, persistence.ErrConflict) {
		t.Fatal("native byte ceiling did not refuse publication")
	}
	after, err := bounded.Usage(ctx)
	if err != nil || after != before {
		t.Fatal("byte ceiling refusal changed counters")
	}
	second, err := persistence.NewGeneration(2, first.Identity.Config, []byte("next"))
	if err != nil {
		t.Fatal(err)
	}
	ref := persistence.ObjectRef{Key: scope + "/generations/" + second.Identity.Digest, Size: int64(len(second.Bytes)), Digest: second.Identity.Digest}
	if out, err := foreign.Replace(ctx, first.Identity, persistence.GenerationPointer{Identity: second.Identity, Payload: ref}); out != persistence.Refused || !errors.Is(err, persistence.ErrConflict) {
		t.Fatal("wrong owner native mutation accepted")
	}
	if out, err := session.CompareAndCommit(ctx, first.Identity, second); out != persistence.Committed || err != nil {
		t.Fatalf("second native publication failed: outcome=%d", out)
	}
	if out, err := pointers.Replace(ctx, first.Identity, persistence.GenerationPointer{Identity: second.Identity, Payload: ref}); out != persistence.Refused || !errors.Is(err, persistence.ErrConflict) {
		t.Fatal("stale native compare accepted")
	}
	got, err = persistence.LoadGenerationPointer(ctx, objects, pointers, scope)
	if err != nil || got.Identity != second.Identity || !bytes.Equal(got.Bytes, second.Bytes) {
		t.Fatal("pointer changed after refusal")
	}
	job := strings.Repeat("b", 32)
	result := []byte("disposable immutable result")
	artifact, out, err := persistence.PublishArtifact(ctx, bounded, scope, job, result)
	if out != persistence.Committed || err != nil {
		t.Fatalf("native artifact publication failed: outcome=%d", out)
	}
	if _, out, err := persistence.PublishArtifact(ctx, bounded, scope, job, []byte("overwrite")); out != persistence.Refused || !errors.Is(err, persistence.ErrConflict) {
		t.Fatal("native overwrite accepted")
	}
	raw, err := persistence.ReadArtifact(ctx, bounded, scope, job, artifact)
	if err != nil || !bytes.Equal(raw, result) {
		t.Fatal("artifact changed after refusal")
	}
	usage, err = bounded.Usage(ctx)
	wantBytes := uint64(len(first.Bytes) + len(second.Bytes) + len(result) + len("overwrite"))
	if err != nil || usage.ChargedBytes != wantBytes || usage.ChargedObjects != limitObjects {
		t.Fatal("native cumulative charges did not retain refused S3 overwrite")
	}
	if _, out, err := persistence.PublishArtifact(ctx, bounded, scope, strings.Repeat("d", 32), []byte("exhausted")); out != persistence.Refused || !errors.Is(err, persistence.ErrConflict) {
		t.Fatal("native object ceiling did not refuse publication")
	}
	if after, err := bounded.Usage(ctx); err != nil || after != usage {
		t.Fatal("object ceiling refusal changed counters")
	}
	if err := session.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := OpenGenerationSession(ctx, bounded, pointers, false)
	if err != nil {
		t.Fatal("exhausted valid budget prevented read-only reopening")
	}
	defer reopened.Close()
	got, err = reopened.Load(ctx)
	if err != nil || got.Identity != second.Identity || !bytes.Equal(got.Bytes, second.Bytes) {
		t.Fatal("exhausted budget changed authoritative generation")
	}
	t.Log("native max-size generation, exact successor, owner refusal, immutable readback, byte/object ceilings and retained overwrite charge passed; fixture retained")
}
