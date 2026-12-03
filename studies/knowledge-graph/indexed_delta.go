package main

import (
	"encoding/json"
	"errors"
	"reflect"
)

// Indices name the previous canonical node array followed by new IDs in
// canonical order. They are scoped to the verified base root, never durable
// identity. Recanonicalize after applying each message.
type indexedDelta struct {
	Base string `json:"base"`
	Root string `json:"root"`
	Remove []int `json:"remove"`
	Add [][]any `json:"add"`
	RemoveEdges [][]any `json:"remove_edges"`
	AddEdges [][]any `json:"add_edges"`
}

func indexDifference(old,next topology)(string,error){
	m:=indexedDelta{Base:root(old),Root:root(next),Remove:[]int{},Add:[][]any{},RemoveEdges:[][]any{},AddEdges:[][]any{}}
	indices:=map[string]int{}
	oldNodes,nextNodes:=map[string]node{},map[string]node{}
	oldEdges,nextEdges:=map[edge]bool{},map[edge]bool{}
	for i,n:=range old.Nodes{indices[n.ID]=i;oldNodes[n.ID]=n}
	for _,n:=range next.Nodes{
		nextNodes[n.ID]=n
		if prior,ok:=oldNodes[n.ID];ok{
			if prior!=n{return "",errors.New("indexed study supports immutable node attributes only")}
		}else{
			indices[n.ID]=len(indices)
			m.Add=append(m.Add,[]any{n.ID,n.Kind,n.Provenance,n.Score,n.Distance})
		}
	}
	for i,n:=range old.Nodes{if _,ok:=nextNodes[n.ID];!ok{m.Remove=append(m.Remove,i)}}
	for _,e:=range old.Edges{oldEdges[e]=true}
	for _,e:=range next.Edges{nextEdges[e]=true}
	for _,e:=range old.Edges{if !nextEdges[e]{m.RemoveEdges=append(m.RemoveEdges,[]any{indices[e.Source],indices[e.Target],e.Type})}}
	for _,e:=range next.Edges{if !oldEdges[e]{m.AddEdges=append(m.AddEdges,[]any{indices[e.Source],indices[e.Target],e.Type})}}
	raw,err:=json.Marshal(m);return string(raw),err
}
func integer(v any)(int,bool){
	n,ok:=v.(float64)
	if !ok||n<0||n>1000000||float64(int(n))!=n{return 0,false}
	return int(n),true
}
func applyIndexedDelta(old topology,wire string)(topology,error){
	var m indexedDelta
	bad:=func()(topology,error){return topology{},errors.New("invalid indexed delta")}
	if err:=json.Unmarshal([]byte(wire),&m);err!=nil{return topology{},err}
	if m.Base!=root(old)||m.Remove==nil||m.Add==nil||m.RemoveEdges==nil||m.AddEdges==nil{return bad()}
	all:=append([]node{},old.Nodes...)
	seen:=map[string]bool{}
	active:=map[int]bool{}
	for i,n:=range all{seen[n.ID]=true;active[i]=true}
	for _,i:=range m.Remove{
		if !active[i]{return bad()};delete(active,i)
	}
	for _,row:=range m.Add{
		if len(row)!=5{return bad()}
		id,a:=row[0].(string);kind,b:=row[1].(string);prov,c:=row[2].(string);score,d:=row[3].(float64);distance,e:=integer(row[4])
		if !a||!b||!c||!d||!e||id==""||kind==""||prov==""||seen[id]{return bad()}
		active[len(all)]=true;seen[id]=true
		all=append(all,node{ID:id,Kind:kind,Provenance:prov,Score:score,Distance:distance})
	}
	parse:=func(row []any)(edge,bool){
		if len(row)!=3{return edge{},false}
		s,a:=integer(row[0]);v,b:=integer(row[1]);k,c:=row[2].(string)
		if !a||!b||!c||s>=len(all)||v>=len(all)||k==""{return edge{},false}
		return edge{all[s].ID,all[v].ID,k},true
	}
	es:=map[edge]bool{}
	for _,e:=range old.Edges{es[e]=true}
	for _,row:=range m.RemoveEdges{e,ok:=parse(row);if !ok||!es[e]{return bad()};delete(es,e)}
	for _,row:=range m.AddEdges{e,ok:=parse(row);if !ok||es[e]{return bad()};es[e]=true}
	t:=topology{Nodes:[]node{},Edges:[]edge{}}
	current:=map[string]bool{}
	for i,n:=range all{if active[i]{t.Nodes=append(t.Nodes,n);current[n.ID]=true}}
	for e:=range es{if !current[e.Source]||!current[e.Target]{return bad()};t.Edges=append(t.Edges,e)}
	canonical(&t)
	if root(t)!=m.Root{return bad()}
	return t,nil
}

func indexedVerified(old,next topology)(string,error){
	wire,err:=indexDifference(old,next);if err!=nil{return "",err}
	got,err:=applyIndexedDelta(old,wire)
	if err!=nil||!reflect.DeepEqual(got,next){return "",errors.New("indexed JSON reconstruction mismatch")}
	return wire,nil
}

// A deterministic size-only decision, not an oracle using future tokens.
// Both choices were independently reconstructed and checked before selection.
func chooseFrame(full,delta string,reset bool)string{
	full="mode=full\n"+full
	delta="mode=delta\n"+delta
	if reset||len(full)<=len(delta){return full}
	return delta
}
