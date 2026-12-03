package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"reflect"
	"sort"
	"strings"

	"github.com/blackwell-systems/bibliomatics/internal/concepts"
	gcf "github.com/blackwell-systems/gcf-go"
)

const maxReport = 8 << 20

type node struct {
	ID string `json:"id"`
	Kind string `json:"kind"`
	Provenance string `json:"provenance"`
	Score float64 `json:"score"`
	Distance int `json:"distance"`
}

type edge struct {
	Source string `json:"source"`
	Target string `json:"target"`
	Type string `json:"type"`
}

type topology struct {
	Nodes []node `json:"nodes"`
	Edges []edge `json:"edges"`
}

func id(kind, value string) (string, error) {
	if value == "" || len(value) > 4096 || strings.ContainsAny(value, "\x00\r\n") {
		return "", errors.New("invalid identifier")
	}
	return kind + ":" + url.PathEscape(value), nil
}

// project preserves only declaration topology. Evidence and ordered events
// remain in the exact report sidecar, never inferred from node distance.
func project(r concepts.Report) (topology, error) {
	t := topology{Nodes: []node{}, Edges: []edge{}}
	if r.SchemaVersion != 1 || r.Vertices == nil || r.Edges == nil || len(r.Vertices) > 10000 || len(r.Edges) > 50000 {
		return t, errors.New("unsupported or oversized study report")
	}
	nodes := map[string]node{}
	declared := map[string]bool{}
	add := func(kind, value string) (string, error) {
		key, err := id(kind, value)
		if err != nil {
			return "", err
		}
		nodes[key] = node{ID:key, Kind:kind, Provenance:"declared"}
		return key, nil
	}
	seen := map[edge]bool{}
	link := func(src, dst, kind string) error {
		e := edge{src,dst,kind}
		if _, ok := nodes[src]; !ok {
			return errors.New("missing source")
		}
		if _, ok := nodes[dst]; !ok || seen[e] {
			return errors.New("missing target or duplicate edge")
		}
		seen[e] = true
		t.Edges = append(t.Edges, e)
		return nil
	}
	for _, v := range r.Vertices {
		if declared[v.ID] {
			return t, errors.New("duplicate concept")
		}
		declared[v.ID] = true
		c, err := add("concept",v.ID)
		if err != nil {
			return t,err
		}
		a, err := add("anchor",v.DefinedAt)
		if err != nil {
			return t,err
		}
		if err := link(c,a,"declares_definition_at"); err != nil {
			return t,err
		}
	}
	for _, e := range r.Edges {
		src, err := id("concept",e.Prerequisite)
		if err != nil {
			return t,err
		}
		dst, err := id("concept",e.Dependent)
		if err != nil {
			return t,err
		}
		if err := link(src,dst,"prerequisite_of"); err != nil {
			return t,err
		}
	}
	for _, n := range nodes {
		t.Nodes = append(t.Nodes,n)
	}
	canonical(&t)
	return t,nil
}

func canonical(t *topology) {
	sort.Slice(t.Nodes,func(i,j int)bool{return t.Nodes[i].ID<t.Nodes[j].ID})
	sort.Slice(t.Edges,func(i,j int)bool{
		a,b:=t.Edges[i],t.Edges[j]
		if a.Source!=b.Source{return a.Source<b.Source}
		if a.Target!=b.Target{return a.Target<b.Target}
		return a.Type<b.Type
	})
}

func encodeGraph(t topology) (string,error) {
	p:=&gcf.Payload{Tool:"publication_topology"}
	for _,n:=range t.Nodes {
		p.Symbols=append(p.Symbols,gcf.Symbol{QualifiedName:n.ID,Kind:n.Kind,Provenance:n.Provenance,Score:n.Score,Distance:n.Distance})
	}
	for _,e:=range t.Edges {
		p.Edges=append(p.Edges,gcf.Edge{Source:e.Source,Target:e.Target,EdgeType:e.Type})
	}
	wire:=gcf.Encode(p)
	got,err:=gcf.Decode(wire)
	if err!=nil{return "",err}
	out:=topology{Nodes:[]node{},Edges:[]edge{}}
	for _,n:=range got.Symbols {
		out.Nodes=append(out.Nodes,node{ID:n.QualifiedName,Kind:n.Kind,Provenance:n.Provenance,Score:n.Score,Distance:n.Distance})
	}
	for _,e:=range got.Edges {
		out.Edges=append(out.Edges,edge{e.Source,e.Target,e.EdgeType})
	}
	canonical(&out)
	if !reflect.DeepEqual(t,out){return "",errors.New("graph round-trip lost or changed topology")}
	return wire,nil
}

func loadReport(name string)(concepts.Report,[]byte,error){
	var r concepts.Report
	f,err:=os.Open(name)
	if err!=nil{return r,nil,err}
	defer f.Close()
	raw,err:=io.ReadAll(io.LimitReader(f,maxReport+1))
	if err!=nil||len(raw)>maxReport{return r,nil,errors.New("report exceeds study limit or unreadable")}
	d:=json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err:=d.Decode(&r);err!=nil{return r,nil,err}
	if err:=d.Decode(new(any));err!=io.EOF{return r,nil,errors.New("trailing report bytes")}
	return r,raw,nil
}

type measurements struct {
	Nodes int `json:"nodes"`
	Edges int `json:"edges"`
	Findings int `json:"findings"`
	ReportSHA256 string `json:"report_sha256"`
	TopologyJSONBytes int `json:"topology_json_bytes"`
	GraphGCFBytes int `json:"graph_gcf_bytes"`
	FullJSONBytes int `json:"full_json_bytes"`
	FullGenericGCFBytes int `json:"full_generic_gcf_bytes"`
	GraphSidecarBytes int `json:"graph_with_exact_report_sidecar_bytes"`
}

func measure(r concepts.Report,raw []byte)(measurements,topology,error){
	var m measurements
	t,err:=project(r)
	if err!=nil{return m,t,err}
	wire,err:=encodeGraph(t)
	if err!=nil{return m,t,err}
	if again,err:=encodeGraph(t);err!=nil||again!=wire{return m,t,errors.New("nondeterministic graph bytes")}
	base,err:=json.Marshal(t)
	if err!=nil{return m,t,err}
	digest:=sha256.Sum256(raw)
	// Encode exact input bytes as a string, not RawMessage: JSON marshaling
	// of RawMessage compacts whitespace and would lose the exact byte identity.
	full:=map[string]any{"topology":t,"report_sha256":hex.EncodeToString(digest[:]),"report":string(raw)}
	fullJSON,err:=json.Marshal(full)
	if err!=nil{return m,t,err}
	var normalized any
	if err:=json.Unmarshal(fullJSON,&normalized);err!=nil{return m,t,err}
	generic,err:=gcf.EncodeGenericChecked(normalized)
	if err!=nil{return m,t,err}
	decoded,err:=gcf.DecodeGeneric(generic)
	if err!=nil{return m,t,err}
	canonicalJSON,err:=json.Marshal(normalized)
	if err!=nil{return m,t,err}
	round,err:=json.Marshal(decoded)
	if err!=nil||!bytes.Equal(canonicalJSON,round){return m,t,errors.New("generic full-record round-trip mismatch")}
	combined,err:=json.Marshal(map[string]any{"graph":wire,"report_sha256":hex.EncodeToString(digest[:]),"report":string(raw)})
	if err!=nil{return m,t,err}
	return measurements{len(t.Nodes),len(t.Edges),len(r.Findings),hex.EncodeToString(digest[:]),len(base),len(wire),len(fullJSON),len(generic),len(combined)},t,nil
}

func run(positive,negative string,w io.Writer)error{
	p,raw,err:=loadReport(positive)
	if err!=nil{return err}
	n,bad,err:=loadReport(negative)
	if err!=nil{return err}
	a,at,err:=measure(p,raw)
	if err!=nil{return err}
	b,bt,err:=measure(n,bad)
	if err!=nil{return err}
	if !reflect.DeepEqual(at,bt)||a.Findings!=0||b.Findings==0||a.ReportSHA256==b.ReportSHA256{
		return errors.New("positive and negative fixture did not demonstrate equal declared topology with distinct validation evidence")
	}
	return json.NewEncoder(w).Encode(map[string]any{"measurement_unit":"UTF-8 bytes; not model tokens","positive":a,"negative":b,"same_declared_topology":true,"distinct_validation_evidence":true})
}

func main(){
	p:=flag.String("report","","positive concept report")
	n:=flag.String("negative","","reversed concept report")
	doc:=flag.String("document","","public parsed document for extended study")
	dep:=flag.String("dependencies","","public dependency report for extended study")
	eval:=flag.Bool("evaluation",false,"generate held-out task definitions and codec arms")
	session:=flag.Bool("sessions",false,"generate verified multi-turn graph workloads")
	flag.Parse()
	if *session{
		if *p!=""||*n!=""||*doc!=""||*dep!=""||*eval||flag.NArg()!=0{flag.Usage();os.Exit(2)}
		if err:=runSessions(os.Stdout);err!=nil{fmt.Fprintln(os.Stderr,err);os.Exit(1)}
		return
	}
	if *eval{
		if *p==""||*n==""||*doc!=""||*dep!=""||flag.NArg()!=0{flag.Usage();os.Exit(2)}
		if err:=runEvaluation(*p,*n,os.Stdout);err!=nil{fmt.Fprintln(os.Stderr,err);os.Exit(1)}
		return
	}
	if *doc!=""||*dep!=""{
		if *p==""||*doc==""||*dep==""||*n!=""||flag.NArg()!=0{flag.Usage();os.Exit(2)}
		if err:=runExtended(*p,*doc,*dep,os.Stdout);err!=nil{fmt.Fprintln(os.Stderr,err);os.Exit(1)}
		return
	}
	if *p==""||*n==""||flag.NArg()!=0{flag.Usage();os.Exit(2)}
	if err:=run(*p,*n,os.Stdout);err!=nil{fmt.Fprintln(os.Stderr,err);os.Exit(1)}
}
