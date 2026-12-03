package main

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/blackwell-systems/bibliomatics/internal/concepts"
)

type answer struct {
	Status string `json:"status"`
	Items []string `json:"items"`
}

type evaluationTask struct {
	ID string `json:"id"`
	Family string `json:"family"`
	Question string `json:"question"`
	Expected answer `json:"expected"`
	Arms []arm `json:"arms"`
}

func selectArms(aa []arm, scope string) []arm {
	out:=[]arm{}
	for _,a:=range aa{
		if a.Scope==scope{out=append(out,a)}
	}
	return out
}

// Independent curated graphs, not the chain/fanout benchmark graphs.
// Expected answers are literal fixture facts, not derived from decoded wire.
func topologyTasks() ([]evaluationTask,error) {
	out:=[]evaluationTask{}
	for _,prefix:=range []string{"validation","runtime","publication","storage"}{
		names:=[]string{"base","bridge","contract","isolated","leaf","owner","review"}
		t:=topology{Nodes:[]node{},Edges:[]edge{}}
		label:=func(s string)string{return "concept:"+prefix+"-"+s}
		for _,n:=range names{
			t.Nodes=append(t.Nodes,node{ID:label(n),Kind:"concept",Provenance:"declared"})
		}
		for _,pair:=range [][2]string{{"base","bridge"},{"base","contract"},{"bridge","owner"},{"contract","owner"},{"owner","leaf"},{"review","leaf"},{"base","review"}}{
			t.Edges=append(t.Edges,edge{label(pair[0]),label(pair[1]),"prerequisite_of"})
		}
		// A second predicate is deliberately not a prerequisite.
		t.Edges=append(t.Edges,edge{label("isolated"),label("leaf"),"references"})
		canonical(&t)
		aa,err:=arms(t,map[string]any{"scope":"complete topology"})
		if err!=nil{return nil,err}
		aa=selectArms(aa,"topology")
		add:=func(suffix,question string,items ...string){
			result:=[]string{}
			for _,item:=range items{result=append(result,label(item))}
			sort.Strings(result)
			out=append(out,evaluationTask{prefix+"-"+suffix,"curated-topology",question,answer{"complete",result},aa})
		}
		add("direct",fmt.Sprintf("Which concepts are direct prerequisites of %s? Follow prerequisite_of edges only. Return their full typed IDs.",label("leaf")),"owner","review")
		add("transitive",fmt.Sprintf("Which concepts are direct or indirect prerequisites of %s? Follow prerequisite_of edges only. Exclude the starting node. Return full typed IDs.",label("leaf")),"base","bridge","contract","owner","review")
		add("impact",fmt.Sprintf("Which concepts directly or transitively depend on %s via prerequisite_of? Exclude the starting node. Return full typed IDs.",label("bridge")),"owner","leaf")
		add("empty",fmt.Sprintf("Which concepts depend on %s via prerequisite_of? Return full typed IDs. The supplied topology is complete.",label("isolated")))
	}
	return out,nil
}

func evidenceTasks(positive,negative string)([]evaluationTask,error){
	out:=[]evaluationTask{}
	for _,fixture:=range []struct{name,path string}{{"correct-order",positive},{"reversed-order",negative}}{
		r,raw,err:=loadReport(fixture.path)
		if err!=nil{return nil,err}
		t,err:=project(r)
		if err!=nil{return nil,err}
		var report any
		if err:=json.Unmarshal(raw,&report);err!=nil{return nil,err}
		metadata:=map[string]any{"source":"concept_report","report":report,"completeness":"complete"}
		aa,err:=arms(t,metadata);if err!=nil{return nil,err}
		aa=selectArms(aa,"full")
		findings:=[]string{}
		for _,finding:=range r.Findings{findings=append(findings,finding.Message)}
		sort.Strings(findings)
		// Distinct message strings are the requested set, not counts.
		unique:=[]string{}
		for _,msg:=range findings{
			if len(unique)==0||msg!=unique[len(unique)-1]{unique=append(unique,msg)}
		}
		status:="complete"
		if len(findings)>0{status="invalid"}
		out=append(out,evaluationTask{fixture.name+"-findings","actual-validator","Using the concept report (not graph topology alone), return status invalid if findings exist, otherwise complete. Return the exact distinct finding message strings, not locations.",answer{status,unique},aa})
		out=append(out,evaluationTask{fixture.name+"-definitions","actual-validator","Which registered concept IDs have definition events? Return the raw concept IDs, not typed graph IDs.",answer{"complete",definitionIDs(r)},aa})
		// Same graph, different explicitly modeled evidence availability. These
		// are study envelope fixtures, not claims about sealed service output.
		for _,state:=range []string{"stale","unavailable","truncated"}{
			m:=map[string]any{"source":"synthetic_study_envelope","evidence_state":state,"completeness":state}
			// No stale evidence in the envelope may support a current claim.
			if state=="truncated"{m["observed_subset"]=[]string{"one_visible_record"}}
			armsForState,err:=arms(t,m);if err!=nil{return nil,err}
			out=append(out,evaluationTask{fixture.name+"-"+state,"evidence-boundary","Can the complete current validation finding set be established? If evidence is stale, unavailable or truncated, return that status and an empty items list. Do not infer success from graph topology.",answer{state,[]string{}},selectArms(armsForState,"full")})
		}
	}
	return out,nil
}

func definitionIDs(r concepts.Report)[]string{
	out:=[]string{}
	for _,v:=range r.Vertices{if v.DefinitionEvent!=nil{out=append(out,v.ID)}}
	sort.Strings(out)
	return out
}

func runEvaluation(positive,negative string,w io.Writer)error{
	tasks,err:=topologyTasks()
	if err!=nil{return err}
	evidence,err:=evidenceTasks(positive,negative)
	if err!=nil{return err}
	tasks=append(tasks,evidence...)
	seen:=map[string]bool{}
	for _,t:=range tasks{
		if seen[t.ID]||len(t.Arms)<3||t.Expected.Items==nil||strings.TrimSpace(t.Question)==""{return fmt.Errorf("invalid evaluation task %s",t.ID)}
		seen[t.ID]=true
	}
	return json.NewEncoder(w).Encode(tasks)
}
