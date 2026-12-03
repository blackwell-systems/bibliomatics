package main

import (
	"reflect"
	"testing"
)

func TestCuratedEvaluationTasks(t *testing.T){
	a,err:=topologyTasks();if err!=nil{t.Fatal(err)}
	b,err:=topologyTasks();if err!=nil||!reflect.DeepEqual(a,b){t.Fatal("non-deterministic task generation",err)}
	if len(a)!=16{t.Fatal(len(a))}
	if got:=a[1].Expected.Items;!reflect.DeepEqual(got,[]string{"concept:validation-base","concept:validation-bridge","concept:validation-contract","concept:validation-owner","concept:validation-review"}){t.Fatal(got)}
	for _,task:=range a{
		if len(task.Arms)!=3{t.Fatal("wrong topology arms")}
		for _,arm:=range task.Arms{if arm.Scope!="topology"{t.Fatal(arm.Scope)}}
	}
}
