package cloudstorage

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/blackwell-systems/bibliomatics/internal/persistence"
)

func TestBudgetChargesBeforeImmutableWrite(t *testing.T) {
	ctx := context.Background()
	s3 := &s3Fixture{}
	db := &dynamoFixture{}
	o, err := NewObjects(s3, "fixture-bucket", "123456789012", "fixture")
	if err != nil {
		t.Fatal(err)
	}
	p, err := NewPointers(db, "fixture-table", "fixture", strings.Repeat("a", 64))
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewBudgetedObjects(o, p, 100, 2)
	if err != nil {
		t.Fatal(err)
	}
	job := strings.Repeat("b", 32)
	db.err = apiError("ConditionalCheckFailedException")
	if _, out, err := persistence.PublishArtifact(ctx, b, "fixture", job, []byte("result")); out != persistence.Refused || !errors.Is(err, persistence.ErrConflict) || s3.put != nil {
		t.Fatal("budget refusal reached S3", out, err)
	}
	db.err = context.DeadlineExceeded
	if _, out, err := persistence.PublishArtifact(ctx, b, "fixture", job, []byte("result")); out != persistence.Unknown || !errors.Is(err, persistence.ErrUnknown) || s3.put != nil {
		t.Fatal("uncertain budget reached S3", out, err)
	}
	db.err = nil
	if _, out, err := persistence.PublishArtifact(ctx, b, "fixture", job, []byte("result")); out != persistence.Committed || err != nil || s3.put == nil {
		t.Fatal("charged write failed", out, err)
	}
	if !strings.Contains(aws.ToString(db.update.ConditionExpression), "#cb <= :remainingb AND #cc <= :remainingc") ||
		!strings.Contains(aws.ToString(db.update.ConditionExpression), "#o = :owner AND #lb = :limitb AND #lc = :limitc") ||
		aws.ToString(db.update.UpdateExpression) != "SET #cb = #cb + :size, #cc = #cc + :one" {
		t.Fatal("missing atomic budget constraints")
	}
	remaining, err := numeric(db.update.ExpressionAttributeValues, ":remainingb")
	if err != nil || remaining != 94 {
		t.Fatal("incorrect byte headroom", remaining, err)
	}
	before := db.update
	if _, out, err := persistence.PublishArtifact(ctx, b, "fixture", job, []byte(strings.Repeat("x", 101))); out != persistence.Refused || err == nil || db.update != before {
		t.Fatal("oversize write reached provider", out, err)
	}
}
