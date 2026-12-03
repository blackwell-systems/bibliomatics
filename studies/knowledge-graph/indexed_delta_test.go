package main

import (
	"reflect"
	"strings"
	"testing"
)
func TestIndexedDeltaAndAdaptive(t *testing.T){
	a,b:=windowGraph(0,32,8,0),windowGraph(4,32,8,1)
	wire,err:=indexedVerified(a,b);if err!=nil{t.Fatal(err)}
	got,err:=applyIndexedDelta(a,wire)
	if err!=nil||!reflect.DeepEqual(got,b){t.Fatal("indexed mismatch",err)}
	if _,err:=applyIndexedDelta(b,wire);err==nil{t.Fatal("wrong base accepted")}
	if _,err:=applyIndexedDelta(a,strings.Replace(wire,root(b),root(a),1));err==nil{t.Fatal("wrong target accepted")}
	if _,err:=applyIndexedDelta(a,`{"base":"bad","remove":[0]}`);err==nil{t.Fatal("invalid delta accepted")}
	if !strings.HasPrefix(chooseFrame("long full","short",false),"mode=delta")||!strings.HasPrefix(chooseFrame("short","long delta",false),"mode=full")||!strings.HasPrefix(chooseFrame("long full","short",true),"mode=full"){t.Fatal("adaptive selection")}
}
