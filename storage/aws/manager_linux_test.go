//go:build linux

package cloudstorage

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blackwell-systems/bibliomatics/internal/operations"
)

func TestAWSLocalManager(t *testing.T) {
	image := os.Getenv("BIBLIOMATICS_AWS_PARSER_IMAGE")
	mount := os.Getenv("BIBLIOMATICS_AWS_MANAGER_MOUNT")
	if image == "" || mount == "" {
		t.Skip("requires reviewed Docker parser and disposable local filesystem")
	}
	ctx := context.Background()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root,"book.adoc"),[]byte("= AWS manager fixture\n\n== Verification\n\nVerified parser.\n"),0600); err != nil { t.Fatal(err) }
	f := newSessionFixture(64<<20,128)
	b,p := sessionParts(t,f,64<<20,128)
	p.table="arn:aws:dynamodb:us-west-2:123456789012:table/fixture"
	m,err := NewLocalManager(b,p,"us-west-2")
	if err != nil { t.Fatal(err) }
	cfg := operations.OperatorConfig{Root:root,Store:filepath.Join(mount,"aws-manager"),ImageID:image,Entry:"book.adoc",Inputs:[]string{"book.adoc"},AllowParse:true}
	info,err := m.Init(ctx,cfg)
	if err != nil { t.Fatal(err) }
	if wrong,err := operations.OpenOperator(cfg); err == nil { wrong.Close(); t.Fatal("filesystem opened AWS store") }
	s,err := m.Open(ctx,cfg)
	if err != nil { t.Fatal(err) }
	defer s.Close()
	if other,err := m.Open(ctx,cfg); err == nil { other.Close(); t.Fatal("second owner accepted") }
	const key = "aws-manager-fixture-0001"
	first,err := s.Run(ctx,info.InputSHA256,key)
	if err != nil || first.Replay || first.Job.State != operations.Succeeded { t.Fatal(first,err) }
	result,err := s.Result(ctx,first.Job.ID)
	if err != nil || result.Receipt == nil { t.Fatal("missing result",err) }
	if err := s.Close(); err != nil { t.Fatal(err) }
	wrong := *m
	wrong.deployment = strings.Repeat("f",64)
	if other,err := wrong.Open(ctx,cfg); err == nil { other.Close(); t.Fatal("wrong deployment accepted") }
	s,err = m.Open(ctx,cfg)
	if err != nil { t.Fatal(err) }
	defer s.Close()
	replay,err := s.Run(ctx,info.InputSHA256,key)
	if err != nil || !replay.Replay || replay.Job.ID != first.Job.ID { t.Fatal(replay,err) }
	again,err := s.Result(ctx,first.Job.ID)
	if err != nil || again.ReceiptSHA256 != result.ReceiptSHA256 || !bytes.Equal(again.Document,result.Document) { t.Fatal("receipt changed",err) }
	if err := os.Remove(filepath.Join(cfg.Store,"state-provider-aws-v1","owner.binding")); err != nil { t.Fatal(err) }
	if _,err := s.List(); !errors.Is(err,operations.ErrQuarantined) { t.Fatal("missing binding did not quarantine",err) }
	if _,err := s.Run(ctx,info.InputSHA256,"aws-manager-fixture-0002"); !errors.Is(err,operations.ErrQuarantined) { t.Fatal("missing binding admitted work",err) }
	t.Log("real Docker parser with stateful AWS SDK double, exact replay and local binding quarantine passed")
}
