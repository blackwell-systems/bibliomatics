package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"sort"
	"strconv"
	"strings"

	gcf "github.com/blackwell-systems/gcf-go"
)

func payload(t topology) *gcf.Payload {
	p:=&gcf.Payload{Tool:"publication_topology"}
	for _,n:=range t.Nodes{p.Symbols=append(p.Symbols,gcf.Symbol{QualifiedName:n.ID,Kind:n.Kind,Score:n.Score,Provenance:n.Provenance,Distance:n.Distance})}
	for _,e:=range t.Edges{p.Edges=append(p.Edges,gcf.Edge{Source:e.Source,Target:e.Target,EdgeType:e.Type})}
	p.PackRoot=gcf.PackRoot(p.Symbols,p.Edges)
	return p
}
func fromPayload(p *gcf.Payload)topology{
	t:=topology{Nodes:[]node{},Edges:[]edge{}}
	for _,n:=range p.Symbols{t.Nodes=append(t.Nodes,node{ID:n.QualifiedName,Kind:n.Kind,Score:n.Score,Provenance:n.Provenance,Distance:n.Distance})}
	for _,e:=range p.Edges{t.Edges=append(t.Edges,edge{e.Source,e.Target,e.EdgeType})}
	canonical(&t);return t
}
func root(t topology)string{return payload(t).PackRoot}

// This receiver is deliberately limited to the pinned encoder's fixed
// unranked immutable node fields and all-target group. It is not a general
// GCF session decoder or a production transport implementation.
type graphReceiver map[int]string
func (c graphReceiver) receive(wire string, expected topology)(graphReceiver,error){
	next:=graphReceiver{}
	for k,v:=range c{next[k]=v}
	lines:=strings.Split(wire,"\n")
	seen:=map[int]bool{}
	inEdges:=false
	for i,line:=range lines{
		if i==0||line==""{continue}
		if strings.HasPrefix(line,"## "){
			if line=="## targets"&&!inEdges{continue}
			if strings.HasPrefix(line,"## edges ["){inEdges=true;continue}
			return nil,errors.New("unsupported session group")
		}
		if inEdges{continue}
		p:=strings.Fields(line)
		if len(p)==0||!strings.HasPrefix(p[0],"@"){return nil,errors.New("invalid session ID")}
		id,err:=strconv.Atoi(strings.TrimPrefix(p[0],"@"))
		if err!=nil||id<0||seen[id]{return nil,errors.New("duplicate or invalid session ID")}
		seen[id]=true
		if strings.HasSuffix(line,"  # previously transmitted"){
			old,ok:=next[id];if !ok{return nil,errors.New("unknown cached reference")}
			lines[i]=old
		}else{
			if len(p)!=5||p[3]!="0.00"{return nil,errors.New("unsupported node fields")}
			if _,ok:=next[id];ok{return nil,errors.New("redeclared session ID")}
			next[id]=line
		}
	}
	got,err:=gcf.Decode(strings.Join(lines,"\n"))
	if err!=nil{return nil,err}
	if got.PackRoot!=root(expected)||!reflect.DeepEqual(fromPayload(got),expected){return nil,errors.New("session reconstruction mismatch")}
	return next,nil
}

// JSON dictionary is independent of the GCF encoder. Its stable IDs are
// assigned on first use; each message transmits active IDs and current edges.
type dictionary struct{
	IDs map[string]int
	Nodes map[int]node
}
func newDictionary()*dictionary{return &dictionary{IDs:map[string]int{},Nodes:map[int]node{}}}
type dictionaryMessage struct{
	Root string `json:"root"`
	New [][]any `json:"new"`
	Active []int `json:"active"`
	Edges [][]any `json:"edges"`
}
func (d *dictionary) message(t topology)(string,error){
	m:=dictionaryMessage{Root:root(t),New:[][]any{},Active:[]int{},Edges:[][]any{}}
	for _,n:=range t.Nodes{
		i,ok:=d.IDs[n.ID]
		if !ok{
			i=len(d.IDs);d.IDs[n.ID]=i;d.Nodes[i]=n
			m.New=append(m.New,[]any{i,n.ID,n.Kind,n.Provenance,n.Score,n.Distance})
		}else if d.Nodes[i]!=n{return "",errors.New("dictionary node changed")}
		m.Active=append(m.Active,i)
	}
	for _,e:=range t.Edges{m.Edges=append(m.Edges,[]any{d.IDs[e.Source],d.IDs[e.Target],e.Type})}
	b,err:=json.Marshal(m);return string(b),err
}
func (d *dictionary) receive(wire string)(topology,error){
	t:=topology{Nodes:[]node{},Edges:[]edge{}}
	var m dictionaryMessage
	if err:=json.Unmarshal([]byte(wire),&m);err!=nil{return t,err}
	for _,row:=range m.New{
		i:=int(row[0].(float64))
		n:=node{ID:row[1].(string),Kind:row[2].(string),Provenance:row[3].(string),Score:row[4].(float64),Distance:int(row[5].(float64))}
		if _,ok:=d.Nodes[i];ok{return t,errors.New("duplicate dictionary index")}
		if _,ok:=d.IDs[n.ID];ok{return t,errors.New("duplicate dictionary ID")}
		d.Nodes[i]=n;d.IDs[n.ID]=i
	}
	active:=map[int]bool{}
	for _,i:=range m.Active{
		n,ok:=d.Nodes[i];if !ok||active[i]{return t,errors.New("unknown or duplicate active ID")}
		active[i]=true;t.Nodes=append(t.Nodes,n)
	}
	for _,e:=range m.Edges{
		s,v:=int(e[0].(float64)),int(e[1].(float64))
		if !active[s]||!active[v]{return t,errors.New("edge outside active set")}
		t.Edges=append(t.Edges,edge{d.Nodes[s].ID,d.Nodes[v].ID,e[2].(string)})
	}
	canonical(&t)
	if root(t)!=m.Root{return t,errors.New("dictionary root mismatch")}
	return t,nil
}

func difference(old,next topology)*gcf.DeltaPayload{
	a,b:=payload(old),payload(next)
	d:=&gcf.DeltaPayload{Tool:"publication_topology",BaseRoot:a.PackRoot,NewRoot:b.PackRoot}
	am,bm:=map[gcf.Symbol]bool{},map[gcf.Symbol]bool{}
	ae,be:=map[gcf.Edge]bool{},map[gcf.Edge]bool{}
	for _,s:=range a.Symbols{am[s]=true}
	for _,s:=range b.Symbols{bm[s]=true}
	for _,e:=range a.Edges{ae[e]=true}
	for _,e:=range b.Edges{be[e]=true}
	for _,s:=range a.Symbols{if !bm[s]{d.Removed=append(d.Removed,s)}}
	for _,s:=range b.Symbols{if !am[s]{d.Added=append(d.Added,s)}}
	for _,e:=range a.Edges{if !be[e]{d.RemovedEdges=append(d.RemovedEdges,e)}}
	for _,e:=range b.Edges{if !ae[e]{d.AddedEdges=append(d.AddedEdges,e)}}
	return d
}
func applyGraphDelta(old topology,wire string)(topology,error){
	d,err:=gcf.DecodeDelta(wire);if err!=nil{return topology{},err}
	p:=payload(old)
	if p.PackRoot!=d.BaseRoot{return topology{},errors.New("wrong delta base")}
	s,e,err:=gcf.VerifyDelta(p.Symbols,p.Edges,d.Removed,d.Added,d.RemovedEdges,d.AddedEdges,d.NewRoot)
	if err!=nil{return topology{},err}
	return fromPayload(&gcf.Payload{Symbols:s,Edges:e}),nil
}

// Positional JSON delta, with the same base/new root and qualified endpoints
// as the GCF delta; metadata fields and unchanged nodes are not resent.
type jsonDelta struct{
	Base string `json:"base"`
	Root string `json:"root"`
	Remove [][]string `json:"remove"`
	Add [][]any `json:"add"`
	RemoveEdges [][]string `json:"remove_edges"`
	AddEdges [][]string `json:"add_edges"`
}
func jsonDifference(d *gcf.DeltaPayload)(string,error){
	m:=jsonDelta{Base:d.BaseRoot,Root:d.NewRoot,Remove:[][]string{},Add:[][]any{},RemoveEdges:[][]string{},AddEdges:[][]string{}}
	for _,s:=range d.Removed{m.Remove=append(m.Remove,[]string{s.Kind,s.QualifiedName})}
	for _,s:=range d.Added{m.Add=append(m.Add,[]any{s.Kind,s.QualifiedName,s.Score,s.Provenance,s.Distance})}
	for _,e:=range d.RemovedEdges{m.RemoveEdges=append(m.RemoveEdges,[]string{e.Source,e.Target,e.EdgeType})}
	for _,e:=range d.AddedEdges{m.AddEdges=append(m.AddEdges,[]string{e.Source,e.Target,e.EdgeType})}
	b,err:=json.Marshal(m);return string(b),err
}
func applyJSONDelta(old topology,wire string)(topology,error){
	var m jsonDelta
	if err:=json.Unmarshal([]byte(wire),&m);err!=nil{return topology{},err}
	if root(old)!=m.Base{return topology{},errors.New("wrong JSON delta base")}
	ns:=map[string]node{};es:=map[edge]bool{}
	for _,n:=range old.Nodes{ns[n.ID]=n}
	for _,e:=range old.Edges{es[e]=true}
	for _,row:=range m.Remove{
		n,ok:=ns[row[1]];if !ok||n.Kind!=row[0]{return topology{},errors.New("unknown removal")}
		delete(ns,row[1])
	}
	for _,row:=range m.Add{
		n:=node{Kind:row[0].(string),ID:row[1].(string),Score:row[2].(float64),Provenance:row[3].(string),Distance:int(row[4].(float64))}
		if _,ok:=ns[n.ID];ok{return topology{},errors.New("duplicate addition")};ns[n.ID]=n
	}
	for _,row:=range m.RemoveEdges{e:=edge{row[0],row[1],row[2]};if !es[e]{return topology{},errors.New("unknown edge removal")};delete(es,e)}
	for _,row:=range m.AddEdges{e:=edge{row[0],row[1],row[2]};if es[e]{return topology{},errors.New("duplicate edge addition")};es[e]=true}
	t:=topology{Nodes:[]node{},Edges:[]edge{}}
	for _,n:=range ns{t.Nodes=append(t.Nodes,n)}
	for e:=range es{
		if _,ok:=ns[e.Source];!ok{return topology{},errors.New("dangling edge")}
		if _,ok:=ns[e.Target];!ok{return topology{},errors.New("dangling edge")}
		t.Edges=append(t.Edges,e)
	}
	canonical(&t)
	if root(t)!=m.Root{return topology{},errors.New("JSON delta root mismatch")}
	return t,nil
}

type sessionArm struct{
	Name string `json:"name"`
	Instructions string `json:"instructions"`
	Turns []string `json:"turns"`
}
type sessionCase struct{
	Name string `json:"case"`
	Window int `json:"window"`
	Shift int `json:"shift"`
	Resets []int `json:"resets"`
	Arms []sessionArm `json:"arms"`
}

func windowGraph(start,size,fanout,edit int)topology{
	t:=topology{Nodes:[]node{},Edges:[]edge{}}
	name:=func(i int)string{return fmt.Sprintf("concept:publication-topic-%04d",i)}
	for i:=start;i<start+size;i++{
		t.Nodes=append(t.Nodes,node{ID:name(i),Kind:"concept",Provenance:"declared"})
		for j:=1;j<=fanout&&i-j>=start;j++{
			if edit>0&&i==start+size/2&&j==1{continue}
			t.Edges=append(t.Edges,edge{name(i-j),name(i),"prerequisite_of"})
		}
	}
	if edit>0{t.Edges=append(t.Edges,edge{name(start),name(start+size/2),"references"})}
	canonical(&t);return t
}

func jsonFull(t topology)(string,error){
	c,err:=compact(t);if err!=nil{return "",err}
	b,err:=json.Marshal(map[string]any{"root":root(t),"nodes":c.Nodes,"edges":c.Edges});return string(b),err
}
func frame(i int,reset bool,wire string)string{
	return fmt.Sprintf("Turn %d; scope=public-study; reset=%t\n%s",i+1,reset,wire)
}
func sessionWorkload(size,shift,fanout int,edit bool)(sessionCase,error){
	c:=sessionCase{Name:fmt.Sprintf("window-%d-shift-%d-fanout-%d-edit-%t",size,shift,fanout,edit),Window:size,Shift:shift,Resets:[]int{1,6},Arms:[]sessionArm{
		{"json_full","Full positional JSON: nodes [id,kind,provenance,score,distance]; edges [sourceIndex,targetIndex,type]; zero-based. Root identifies topology.",nil},
		{"gcf_full","Full GCF: @id kind name score provenance; @target<@source predicate. Root identifies topology.",nil},
		{"json_dictionary","JSON dictionary: new rows [index,id,kind,provenance,score,distance], active indices and current edges [sourceIndex,targetIndex,type]. Reset clears cache; root identifies topology.",nil},
		{"gcf_session","GCF @id kind name score provenance; @target<@source predicate; bare @id refers to previous declaration. Reset clears cache; root identifies topology.",nil},
		{"json_delta","Reset: full positional JSON. Other turns: base/root, remove [kind,id], add [kind,id,score,provenance,distance], remove_edges/add_edges [source,target,type]. Apply only to matching base.",nil},
		{"gcf_delta","Reset: full GCF. Other turns: base_root/new_root; removed kind name, added @id kind name score provenance distance, edge changes source -> target predicate. Apply only to matching base.",nil},
		{"json_indexed_delta","Reset: full positional JSON. Delta base/root; remove indices, add node rows [id,kind,provenance,score,distance], edge changes [sourceIndex,targetIndex,type]. Indices refer to previous canonical node array then appended new nodes. Apply only to matching base; recanonicalize by ID.",nil},
		{"json_adaptive","mode=full: positional JSON nodes [id,kind,provenance,score,distance], edges [sourceIndex,targetIndex,type]. mode=delta: base/root; remove indices, add node rows, edge changes using previous canonical nodes then appended new nodes. Apply only to matching base; recanonicalize by ID.",nil},
		{"gcf_adaptive","mode=full: GCF @id kind name score provenance; @target<@source predicate. mode=delta: base_root/new_root, removed kind name, added @id kind name score provenance distance, edge changes source -> target predicate. Apply only to matching base.",nil},
	}}
	sess:=gcf.NewSession();receiver:=graphReceiver{}
	sendDict,recvDict:=newDictionary(),newDictionary()
	var prior topology
	for i:=0;i<10;i++{
		reset:=i==0||i==5
		if reset{sess.Reset();receiver=graphReceiver{};sendDict,recvDict=newDictionary(),newDictionary()}
		change:=0;if edit&&i%2==1{change=1}
		t:=windowGraph(i*shift,size,fanout,change)
		p:=payload(t)
		full,err:=jsonFull(t);if err!=nil{return c,err}
		gfull:=gcf.Encode(p)
		decoded,err:=gcf.Decode(gfull);if err!=nil||decoded.PackRoot!=p.PackRoot||!reflect.DeepEqual(fromPayload(decoded),t){return c,errors.New("full GCF mismatch")}
		jdict,err:=sendDict.message(t);if err!=nil{return c,err}
		got,err:=recvDict.receive(jdict);if err!=nil||!reflect.DeepEqual(got,t){return c,errors.New("JSON dictionary mismatch")}
		gwire:=gcf.EncodeWithSession(p,sess)
		receiver,err=receiver.receive(gwire,t);if err!=nil{return c,err}
		jdelta,gdelta,indexed:=full,gfull,full
		if !reset{
			d:=difference(prior,t)
			jdelta,err=jsonDifference(d);if err!=nil{return c,err}
			gdelta=gcf.EncodeDelta(d)
			a,err:=applyJSONDelta(prior,jdelta);if err!=nil||!reflect.DeepEqual(a,t){return c,errors.New("JSON delta mismatch")}
			b,err:=applyGraphDelta(prior,gdelta);if err!=nil||!reflect.DeepEqual(b,t){return c,errors.New("GCF delta mismatch")}
			indexed,err=indexedVerified(prior,t);if err!=nil{return c,err}
		}
		for j,wire:=range []string{full,gfull,jdict,gwire,jdelta,gdelta,indexed,chooseFrame(full,indexed,reset),chooseFrame(gfull,gdelta,reset)}{c.Arms[j].Turns=append(c.Arms[j].Turns,frame(i,reset,wire))}
		prior=t
	}
	return c,nil
}
func runSessions(w io.Writer)error{
	cases:=[]sessionCase{}
	for _,size:=range []int{32,128}{
		for _,shift:=range []int{0,size/8,size/2,size}{
			for _,fanout:=range []int{1,8}{
				c,err:=sessionWorkload(size,shift,fanout,shift==0);if err!=nil{return err}
				cases=append(cases,c)
			}
		}
	}
	sort.Slice(cases,func(i,j int)bool{return cases[i].Name<cases[j].Name})
	return json.NewEncoder(w).Encode(cases)
}
