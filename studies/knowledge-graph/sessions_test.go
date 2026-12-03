package main

import (
	"reflect"
	"testing"

	gcf "github.com/blackwell-systems/gcf-go"
)
func TestSessionWorkloads(t *testing.T){
	for _,shift:=range []int{0,4,16,32}{
		c,err:=sessionWorkload(32,shift,8,shift==0)
		if err!=nil{t.Fatal(shift,err)}
		if len(c.Arms)!=6||len(c.Arms[0].Turns)!=10{t.Fatal("incomplete workload")}
	}
}
func TestDeltaWrongBaseAndSessionReset(t *testing.T){
	a,b,c:=windowGraph(0,32,1,0),windowGraph(4,32,1,0),windowGraph(8,32,1,0)
	d:=difference(a,b)
	wire:=gcf.EncodeDelta(d)
	got,err:=applyGraphDelta(a,wire)
	if err!=nil||!reflect.DeepEqual(got,b){t.Fatal("delta mismatch",err)}
	if _,err:=applyGraphDelta(c,wire);err==nil{t.Fatal("wrong GCF base accepted")}
	j,err:=jsonDifference(d);if err!=nil{t.Fatal(err)}
	if _,err:=applyJSONDelta(c,j);err==nil{t.Fatal("wrong JSON base accepted")}
	s:=gcf.NewSession()
	r,err:=(graphReceiver{}).receive(gcf.EncodeWithSession(payload(a),s),a)
	if err!=nil{t.Fatal(err)}
	second:=gcf.EncodeWithSession(payload(b),s)
	if _,err:=r.receive(second,b);err!=nil{t.Fatal(err)}
	if _,err:=(graphReceiver{}).receive(second,b);err==nil{t.Fatal("missing session cache accepted")}
	s.Reset()
	if _,err:=(graphReceiver{}).receive(gcf.EncodeWithSession(payload(b),s),b);err!=nil{t.Fatal(err)}
}
