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
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	if _, err := pointers.Load(ctx); !errors.Is(err, persistence.ErrAbsent) {
		t.Fatal("fixture must contain an empty preprovisioned owner row")
	}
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
	if out, err := persistence.PublishGenerationPointer(ctx, objects, pointers, scope, persistence.Identity{}, first); out != persistence.Committed || err != nil {
		t.Fatalf("first native publication failed: outcome=%d", out)
	}
	got, err := persistence.LoadGenerationPointer(ctx, objects, pointers, scope)
	if err != nil || got.Identity != first.Identity || !bytes.Equal(got.Bytes, first.Bytes) {
		t.Fatal("maximum generation roundtrip failed")
	}
	second, err := persistence.NewGeneration(2, first.Identity.Config, []byte("next"))
	if err != nil {
		t.Fatal(err)
	}
	ref := persistence.ObjectRef{Key: scope + "/generations/" + second.Identity.Digest, Size: int64(len(second.Bytes)), Digest: second.Identity.Digest}
	if out, err := foreign.Replace(ctx, first.Identity, persistence.GenerationPointer{Identity: second.Identity, Payload: ref}); out != persistence.Refused || !errors.Is(err, persistence.ErrConflict) {
		t.Fatal("wrong owner native mutation accepted")
	}
	if out, err := persistence.PublishGenerationPointer(ctx, objects, pointers, scope, first.Identity, second); out != persistence.Committed || err != nil {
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
	artifact, out, err := persistence.PublishArtifact(ctx, objects, scope, job, result)
	if out != persistence.Committed || err != nil {
		t.Fatalf("native artifact publication failed: outcome=%d", out)
	}
	if _, out, err := persistence.PublishArtifact(ctx, objects, scope, job, []byte("overwrite")); out != persistence.Refused || !errors.Is(err, persistence.ErrConflict) {
		t.Fatal("native overwrite accepted")
	}
	raw, err := persistence.ReadArtifact(ctx, objects, scope, job, artifact)
	if err != nil || !bytes.Equal(raw, result) {
		t.Fatal("artifact changed after refusal")
	}
	t.Log("native 8 MiB pointer publication, exact successor, stale/foreign owner refusal and S3 create-only readback passed; fixture retained for operator cleanup")
}
