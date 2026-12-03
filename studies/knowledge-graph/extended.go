package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"sort"
	"strconv"

	"github.com/blackwell-systems/bibliomatics/internal/concepts"
	"github.com/blackwell-systems/bibliomatics/internal/document"
	"github.com/blackwell-systems/bibliomatics/internal/validation"
	gcf "github.com/blackwell-systems/gcf-go"
)

// This is a report-only experiment. The caller supplies public fixtures,
// not an authoritative sealed service snapshot. The sources remain exact.
func extended(r concepts.Report, d document.Document, g validation.DependencyGraph) (topology,error) {
	t,err:=project(r)
	if err!=nil{return t,err}
	if d.Parser==nil||len(d.Nodes)>10000||len(d.Inline)>50000{return t,errors.New("unsupported document")}
	nodes:=map[string]node{}
	edges:=map[edge]bool{}
	for _,n:=range t.Nodes{nodes[n.ID]=n}
	for _,e:=range t.Edges{edges[e]=true}
	add:=func(kind,value,prov string)(string,error){
		key,err:=id(kind,value)
		if err!=nil{return "",err}
		if n,ok:=nodes[key];ok{
			if n.Kind!=kind{return "",errors.New("identity collision")}
			return key,nil
		}
		if len(nodes)>=30000{return "",errors.New("node budget")}
		nodes[key]=node{ID:key,Kind:kind,Provenance:prov}
		return key,nil
	}
	link:=func(s,d,k string)error{
		e:=edge{s,d,k}
		if _,ok:=nodes[s];!ok{return errors.New("missing source")}
		if _,ok:=nodes[d];!ok{return errors.New("missing target")}
		if !edges[e]&&len(edges)>=150000{return errors.New("edge budget")}
		edges[e]=true
		return nil
	}
	anchors:=map[string]bool{}
	for _,a:=range d.Anchors(){anchors[a]=true}
	for _,v:=range r.Vertices{
		if !anchors[v.DefinedAt]{return t,errors.New("concept anchor not present in document")}
	}
	entry,err:=add("entry",d.Entry,"parser")
	if err!=nil{return t,err}
	blockIDs:=make([]string,len(d.Nodes))
	for i:=range d.Nodes{
		blockIDs[i],err=add("block",strconv.Itoa(i),"parser")
		if err!=nil{return t,err}
	}
	for i,n:=range d.Nodes{
		parent:=entry
		if n.Parent!=nil{
			if *n.Parent<0||*n.Parent>=i{return t,errors.New("invalid parent")}
			parent=blockIDs[*n.Parent]
		}
		if err:=link(parent,blockIDs[i],"contains");err!=nil{return t,err}
		if n.ID!=""{
			a,err:=add("anchor",n.ID,"parser")
			if err!=nil{return t,err}
			if err:=link(blockIDs[i],a,"has_block_anchor");err!=nil{return t,err}
		}
		if n.Path!=""{
			f,err:=add("file",n.Path,"parser")
			if err!=nil{return t,err}
			if err:=link(blockIDs[i],f,"source_file");err!=nil{return t,err}
		}
	}
	for _,n:=range d.Inline{
		if n.Kind!="xref"{continue}
		external,_:=n.Attributes["path"].(string)
		ref,_:=n.Attributes["refid"].(string)
		if external!=""||ref==""{continue} // not a local resolved reference
		if n.Owner<0||n.Owner>=len(blockIDs){return t,errors.New("invalid owner")}
		kind,predicate:="anchor","references_anchor"
		if !anchors[ref]{kind,predicate="unresolved_anchor","unresolved_reference"}
		a,err:=add(kind,ref,"parser")
		if err!=nil{return t,err}
		if err:=link(blockIDs[n.Owner],a,predicate);err!=nil{return t,err}
	}
	found:=false
	for _,row:=range g.Entries{
		if row.Entry==d.Entry{found=true}
		e,err:=add("entry",row.Entry,"dependency_report")
		if err!=nil{return t,err}
		for _,group:=range []struct{names []string;kind string}{
			{row.Required,"requires_file"},{row.MissingOptional,"missing_optional_file"},
		}{
			for _,name:=range group.names{
				f,err:=add("file",name,"dependency_report")
				if err!=nil{return t,err}
				if err:=link(f,e,group.kind);err!=nil{return t,err}
			}
		}
	}
	if !found{return t,errors.New("document entry absent from dependency report")}
	// Global patterns remain explicit metadata, not inferred file links.
	t=topology{Nodes:[]node{},Edges:[]edge{}}
	for _,n:=range nodes{t.Nodes=append(t.Nodes,n)}
	for e:=range edges{t.Edges=append(t.Edges,e)}
	canonical(&t)
	return t,nil
}

// Compact positional JSON is an intentionally stronger baseline than repeated
// object keys. Exact topology reconstruction is checked before measuring.
type compactTopology struct {
	Nodes [][]any `json:"nodes"`
	Edges [][]any `json:"edges"`
}
func compact(t topology)(compactTopology,error){
	c:=compactTopology{Nodes:[][]any{},Edges:[][]any{}}
	index:=map[string]int{}
	for i,n:=range t.Nodes{
		if _,ok:=index[n.ID];ok{return c,errors.New("duplicate ID")}
		index[n.ID]=i
		c.Nodes=append(c.Nodes,[]any{n.ID,n.Kind,n.Provenance,n.Score,n.Distance})
	}
	for _,e:=range t.Edges{
		s,ok:=index[e.Source];if !ok{return c,errors.New("missing source")}
		d,ok:=index[e.Target];if !ok{return c,errors.New("missing target")}
		c.Edges=append(c.Edges,[]any{s,d,e.Type})
	}
	raw,err:=json.Marshal(c);if err!=nil{return c,err}
	var back compactTopology
	if err:=json.Unmarshal(raw,&back);err!=nil{return c,err}
	out:=topology{Nodes:[]node{},Edges:[]edge{}}
	for _,row:=range back.Nodes{
		out.Nodes=append(out.Nodes,node{ID:row[0].(string),Kind:row[1].(string),Provenance:row[2].(string),Score:row[3].(float64),Distance:int(row[4].(float64))})
	}
	for _,row:=range back.Edges{
		out.Edges=append(out.Edges,edge{out.Nodes[int(row[0].(float64))].ID,out.Nodes[int(row[1].(float64))].ID,row[2].(string)})
	}
	if !reflect.DeepEqual(t,out){return c,errors.New("compact JSON mismatch")}
	return c,nil
}

type arm struct {
	Name string `json:"name"`
	Scope string `json:"scope"`
	Instructions string `json:"instructions"`
	Payload string `json:"payload"`
}
func arms(t topology, metadata any)([]arm,error){
	wire,err:=encodeGraph(t);if err!=nil{return nil,err}
	rows,err:=compact(t);if err!=nil{return nil,err}
	out:=[]arm{}
	add:=func(name,scope,instructions string,data any)error{
		raw,err:=json.Marshal(data)
		if err!=nil{return err}
		out=append(out,arm{name,scope,instructions,string(raw)})
		return nil
	}
	objectHelp:="Nodes have stable typed IDs; edges are directed source to target. Score 0 means unranked, not confidence."
	rowHelp:="Node rows [id,kind,provenance,score,distance]; edge rows [sourceIndex,targetIndex,type], zero-based indices into nodes. Score 0 means unranked."
	graphHelp:="GCF graph: @id kind qualified_name score provenance; @target<@source predicate; score 0 means unranked. IDs are payload-local."
	if err:=add("json_objects","topology",objectHelp,t);err!=nil{return nil,err}
	if err:=add("json_rows","topology",rowHelp,rows);err!=nil{return nil,err}
	out=append(out,arm{"gcf_graph","topology",graphHelp,wire})
	for _,v:=range []struct{name,help string;data any}{
		{"json_objects_full",objectHelp,t},{"json_rows_full",rowHelp,rows},{"gcf_graph_full",graphHelp,wire},
	}{
		if err:=add(v.name,"full",v.help+" Metadata contains source reports; do not infer validation success from topology.",map[string]any{"graph":v.data,"metadata":metadata});err!=nil{return nil,err}
	}
	full,err:=json.Marshal(map[string]any{"graph":t,"metadata":metadata});if err!=nil{return nil,err}
	var normalized any
	if err:=json.Unmarshal(full,&normalized);err!=nil{return nil,err}
	generic,err:=gcf.EncodeGenericChecked(normalized);if err!=nil{return nil,err}
	decoded,err:=gcf.DecodeGeneric(generic);if err!=nil{return nil,err}
	want,err:=json.Marshal(normalized);if err!=nil{return nil,err}
	got,err:=json.Marshal(decoded);if err!=nil||!bytes.Equal(want,got){return nil,errors.New("generic semantic mismatch")}
	out=append(out,arm{"gcf_generic_full","full",objectHelp+" GCF generic uses named sections and positional schemas; metadata is source reports.",generic})
	return out,nil
}

func readBounded(name string)([]byte,error){
	f,err:=os.Open(name);if err!=nil{return nil,err};defer f.Close()
	raw,err:=io.ReadAll(io.LimitReader(f,maxReport+1))
	if err!=nil||len(raw)>maxReport{return nil,errors.New("study report limit")}
	return raw,nil
}

func runExtended(conceptPath,docPath,depPath string,w io.Writer)error{
	r,raw,err:=loadReport(conceptPath);if err!=nil{return err}
	docRaw,err:=readBounded(docPath);if err!=nil{return err}
	depRaw,err:=readBounded(depPath);if err!=nil{return err}
	d,err:=document.Decode(docRaw);if err!=nil{return err}
	g,err:=validation.DecodeDependencyGraph(depRaw);if err!=nil{return err}
	t,err:=extended(r,d,g);if err!=nil{return err}
	// Preserve the same structured source values and exact original byte
	// digests in all full arms. Formatting itself is not a semantic field.
	metadata:=map[string]any{}
	for name,data:=range map[string][]byte{"concepts":raw,"document":docRaw,"dependencies":depRaw}{
		var v any
		if err:=json.Unmarshal(data,&v);err!=nil{return err}
		h:=sha256.Sum256(data)
		metadata[name]=map[string]any{"sha256":hex.EncodeToString(h[:]),"report":v}
	}
	aa,err:=arms(t,metadata);if err!=nil{return err}
	counts:=map[string]int{}
	for _,e:=range t.Edges{counts[e.Type]++}
	if counts["references_anchor"]<1||counts["requires_file"]<1{return errors.New("public fixture lacks expected relations")}
	cases:=[]map[string]any{{"case":"public-acceptance","nodes":len(t.Nodes),"edges":len(t.Edges),"predicates":counts,"arms":aa}}
	for _,size:=range []int{32,256,1024}{
		for _,fanout:=range []int{1,8}{
			synthetic:=topology{Nodes:[]node{},Edges:[]edge{}}
			for i:=0;i<size;i++{
				key:=fmt.Sprintf("concept:topic-%04d",i)
				synthetic.Nodes=append(synthetic.Nodes,node{ID:key,Kind:"concept",Provenance:"declared"})
				for j:=1;j<=fanout&&j<=i;j++{
					synthetic.Edges=append(synthetic.Edges,edge{fmt.Sprintf("concept:topic-%04d",i-j),key,"prerequisite_of"})
				}
			}
			canonical(&synthetic)
			graph,err:=encodeGraph(synthetic);if err!=nil{return err}
			rows,err:=compact(synthetic);if err!=nil{return err}
			j1,_:=json.Marshal(synthetic);j2,_:=json.Marshal(rows)
			cases=append(cases,map[string]any{"case":fmt.Sprintf("synthetic-%d-fanout-%d",size,fanout),"nodes":size,"edges":len(synthetic.Edges),"arms":[]arm{
				{"json_objects","topology","Directed source to target; score 0 unranked.",string(j1)},
				{"json_rows","topology","Nodes [id,kind,provenance,score,distance], edges [sourceIndex,targetIndex,type], zero-based.",string(j2)},
				{"gcf_graph","topology","GCF @id kind name score provenance; @target<@source predicate; score 0 unranked.",graph},
			}})
		}
	}
	return json.NewEncoder(w).Encode(cases)
}

func sortedImpact(t topology,changed string,g validation.DependencyGraph)[]string{
	key,_:=id("file",changed)
	affected:=map[string]bool{}
	all:=false
	for _,s:=range g.GlobalDependencies{if changed==s{all=true}}
	for _,s:=range g.GlobalPrefixes{if len(changed)>=len(s)&&changed[:len(s)]==s{all=true}}
	for _,e:=range t.Edges{
		if (e.Type=="requires_file"||e.Type=="missing_optional_file")&&(all||e.Source==key){affected[e.Target]=true}
	}
	if all{
		for _,r:=range g.Entries{k,_:=id("entry",r.Entry);affected[k]=true}
	}
	out:=[]string{};for k:=range affected{out=append(out,k)};sort.Strings(out);return out
}
