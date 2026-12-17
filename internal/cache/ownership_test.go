package cache

import (
	"context"
	"io"
	"testing"
)

func TestBatchExclusiveOwnership(t *testing.T) {
	root, plan := batchFixture(t)
	unlock, err := lockWorkspace(root, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := RunBatch(context.Background(), root, plan, 2, false, io.Discard); err == nil {
		unlock()
		t.Fatal("accepted competing batch")
	}
	s := plan.Stages[0]
	req := Request{Inputs: s.Inputs, Output: s.Output, Identity: s.Identity, Command: s.Command}
	if _, err := Render(context.Background(), root, req, io.Discard, io.Discard); err == nil {
		unlock()
		t.Fatal("accepted standalone render during batch")
	}
	unlock()
	if _, err := RunBatch(context.Background(), root, plan, 2, false, io.Discard); err != nil {
		t.Fatal(err)
	}
}
