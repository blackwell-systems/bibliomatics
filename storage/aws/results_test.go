package cloudstorage

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/blackwell-systems/bibliomatics/internal/persistence"
)

func TestRemoteResultInventory(t *testing.T) {
	ctx:=context.Background()
	f:=newSessionFixture(1024,10)
	b,_:=sessionParts(t,f,1024,10)
	r,err:=newRemoteResults(b)
	if err!=nil { t.Fatal(err) }
	id:=strings.Repeat("a",32)
	raw:=[]byte("result")
	if out,err:=r.PublishResult(ctx,id,raw);out!=persistence.Committed||err!=nil { t.Fatal(out,err) }
	got,err:=r.ReadResult(ctx,id)
	if err!=nil||!bytes.Equal(got,raw) { t.Fatal(got,err) }
	list,err:=r.Inventory(ctx,1)
	if err!=nil||len(list)!=1||list[0].JobID!=id||list[0].Size!=int64(len(raw)) { t.Fatal(list,err) }
	if out,err:=r.PublishResult(ctx,id,[]byte("other"));out!=persistence.Refused||!errors.Is(err,persistence.ErrConflict) { t.Fatal(out,err) }
	if out,err:=r.PublishResult(ctx,strings.Repeat("b",32),raw);out!=persistence.Committed||err!=nil { t.Fatal(out,err) }
	if _,err:=r.Inventory(ctx,1);!errors.Is(err,persistence.ErrInvalid) { t.Fatal("partial inventory accepted",err) }
	f.objects["fixture/results/invalid"]=raw
	if _,err:=r.Inventory(ctx,10);!errors.Is(err,persistence.ErrInvalid) { t.Fatal("malformed inventory accepted",err) }
}
