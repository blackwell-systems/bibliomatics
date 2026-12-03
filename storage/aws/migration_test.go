package cloudstorage

import (
	"context"
	"errors"
	"testing"

	"github.com/blackwell-systems/bibliomatics/internal/persistence"
)

func TestHistoricalSeedIsSeparateAndCreateOnly(t *testing.T) {
	ctx:=context.Background()
	f:=newSessionFixture(1024,10)
	b,p:=sessionParts(t,f,1024,10)
	g:=sessionGeneration(t,42,"historical")
	s,err:=OpenGenerationSession(ctx,b,p,true)
	if err!=nil {t.Fatal(err)}
	if out,err:=s.CompareAndCommit(ctx,persistence.Identity{},g);out!=persistence.Refused||err==nil {t.Fatal("ordinary initialization accepted history",out,err)}
	s.Close()
	if err:=seedMigration(ctx,b,p,g);err!=nil {t.Fatal(err)}
	got,err:=persistence.LoadGenerationPointer(ctx,b,p,"fixture")
	if err!=nil||got.Identity!=g.Identity {t.Fatal(got,err)}
	if err:=seedMigration(ctx,b,p,g);!errors.Is(err,persistence.ErrConflict){t.Fatal("second import accepted",err)}
	if f.puts!=1||f.pointerWrites!=1 {t.Fatal("second import mutated")}
	s,err=OpenGenerationSession(ctx,b,p,false)
	if err!=nil{t.Fatal(err)}
	defer s.Close()
	next:=sessionGeneration(t,43,"successor")
	if out,err:=s.CompareAndCommit(ctx,g.Identity,next);out!=persistence.Committed||err!=nil {t.Fatal(out,err)}
}

func TestHistoricalSeedRetainsUncertainCharge(t *testing.T) {
	ctx:=context.Background()
	f:=newSessionFixture(1024,10)
	b,p:=sessionParts(t,f,1024,10)
	g:=sessionGeneration(t,42,"historical")
	f.pointerFault="before"
	if err:=seedMigration(ctx,b,p,g);!errors.Is(err,persistence.ErrUnknown){t.Fatal(err)}
	f.pointerFault=""
	if _,err:=p.Load(ctx);!errors.Is(err,persistence.ErrAbsent){t.Fatal(err)}
	u,err:=b.Usage(ctx)
	if err!=nil||u.ChargedObjects!=1||u.ChargedBytes!=uint64(len(g.Bytes)){t.Fatal(u,err)}
	if err:=seedMigration(ctx,b,p,g);!errors.Is(err,persistence.ErrConflict){t.Fatal("uncertain import retried",err)}
	if f.puts!=1||f.pointerWrites!=1 {t.Fatal("retry mutated")}
}
