package main

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/blackwell-systems/bibliomatics/internal/concepts"
)

func sample() concepts.Report {
	return concepts.Report{
		SchemaVersion:1,
		Vertices:[]concepts.Vertex{
			{ID:"value with spaces",Concept:concepts.Concept{DefinedAt:"same-anchor",Requires:[]string{}}},
			{ID:"函数",Concept:concepts.Concept{DefinedAt:"same-anchor",Requires:[]string{"value with spaces"}}},
		},
		Edges:[]concepts.Edge{{Prerequisite:"value with spaces",Dependent:"函数"}},
	}
}

func TestProjectionDeterminismAndCodec(t *testing.T){
	r:=sample()
	a,err:=project(r)
	if err!=nil{t.Fatal(err)}
	r.Vertices[0],r.Vertices[1]=r.Vertices[1],r.Vertices[0]
	b,err:=project(r)
	if err!=nil||!reflect.DeepEqual(a,b){t.Fatal(a,b,err)}
	if len(a.Nodes)!=3||len(a.Edges)!=3{t.Fatal(a)}
	if _,err:=encodeGraph(a);err!=nil{t.Fatal(err)}
	raw,err:=json.Marshal(r)
	if err!=nil{t.Fatal(err)}
	if _,_,err:=measure(r,raw);err!=nil{t.Fatal(err)}
}

func TestProjectionRejectsInvalidTopology(t *testing.T){
	for _,change:=range []func(*concepts.Report){
		func(r *concepts.Report){r.Edges[0].Dependent="absent"},
		func(r *concepts.Report){r.Edges=append(r.Edges,r.Edges[0])},
		func(r *concepts.Report){r.Vertices=append(r.Vertices,r.Vertices[0])},
		func(r *concepts.Report){r.Vertices[0].ID="bad\nline"},
	}{
		r:=sample()
		change(&r)
		if _,err:=project(r);err==nil{t.Fatal("invalid topology accepted")}
	}
}
