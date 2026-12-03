package main

import (
	"reflect"
	"testing"
	"github.com/blackwell-systems/bibliomatics/internal/document"
	"github.com/blackwell-systems/bibliomatics/internal/validation"
)

func TestDependencyImpactParity(t *testing.T){
	r:=sample()
	owner:=0
	d:=document.Document{Entry:"book.adoc",Parser:&document.Parser{Name:"fixture",Version:"1"},Nodes:[]document.Node{{ID:"same-anchor"},{Parent:&owner}},Catalog:[]string{"same-anchor"},Inline:[]document.Inline{{Kind:"xref",Owner:1,Attributes:map[string]any{"refid":"same-anchor"}},{Kind:"xref",Owner:1,Attributes:map[string]any{"refid":"missing"}}}}
	g:=validation.DependencyGraph{SchemaVersion:1,Entries:[]validation.EntryDependencies{{Entry:"book.adoc",Required:[]string{"chapter.adoc"},MissingOptional:[]string{"optional.adoc"}},{Entry:"other.adoc",Required:[]string{},MissingOptional:[]string{}}},GlobalDependencies:[]string{"config.json"},GlobalPrefixes:[]string{"assets/"}}
	top,err:=extended(r,d,g);if err!=nil{t.Fatal(err)}
	for _,changed:=range []string{"chapter.adoc","optional.adoc","config.json","assets/a","unrelated"}{
		want:=[]string{}
		for _,row:=range g.Affected([]string{changed}){k,_:=id("entry",row.Entry);want=append(want,k)}
		if got:=sortedImpact(top,changed,g);!reflect.DeepEqual(got,want){t.Fatal(changed,got,want)}
	}
	if _,err:=compact(top);err!=nil{t.Fatal(err)}
	if _,err:=encodeGraph(top);err!=nil{t.Fatal(err)}
}
