//go:build linux

package cloudstorage

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/blackwell-systems/bibliomatics/internal/operations"
	"github.com/blackwell-systems/bibliomatics/internal/persistence"
)

func TestAWSLocalManager(t *testing.T) {
	image := os.Getenv("BIBLIOMATICS_AWS_PARSER_IMAGE")
	mount := os.Getenv("BIBLIOMATICS_AWS_MANAGER_MOUNT")
	if image == "" || mount == "" {
		t.Skip("requires reviewed Docker parser and disposable local filesystem")
	}
	ctx := context.Background()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root,"book.adoc"),[]byte("= AWS manager fixture\n\n== Verification\n\nVerified parser.\n"),0600); err != nil { t.Fatal(err) }
	f := newSessionFixture(64<<20,128)
	b,p := sessionParts(t,f,64<<20,128)
	p.table="arn:aws:dynamodb:us-west-2:123456789012:table/fixture"
	m,err := NewLocalManager(b,p,"us-west-2")
	if err != nil { t.Fatal(err) }
	cfg := operations.OperatorConfig{Root:root,Store:filepath.Join(mount,"aws-manager"),ImageID:image,Entry:"book.adoc",Inputs:[]string{"book.adoc"},AllowParse:true}
	info,err := m.Init(ctx,cfg)
	if err != nil { t.Fatal(err) }
	if wrong,err := operations.OpenOperator(cfg); err == nil { wrong.Close(); t.Fatal("filesystem opened AWS store") }
	s,err := m.Open(ctx,cfg)
	if err != nil { t.Fatal(err) }
	defer s.Close()
	if other,err := m.Open(ctx,cfg); err == nil { other.Close(); t.Fatal("second owner accepted") }
	const key = "aws-manager-fixture-0001"
	first,err := s.Run(ctx,info.InputSHA256,key)
	if err != nil || first.Replay || first.Job.State != operations.Succeeded { t.Fatal(first,err) }
	result,err := s.Result(ctx,first.Job.ID)
	if err != nil || result.Receipt == nil { t.Fatal("missing result",err) }
	if err := s.Close(); err != nil { t.Fatal(err) }
	wrong := *m
	wrong.deployment = strings.Repeat("f",64)
	if other,err := wrong.Open(ctx,cfg); err == nil { other.Close(); t.Fatal("wrong deployment accepted") }
	s,err = m.Open(ctx,cfg)
	if err != nil { t.Fatal(err) }
	defer s.Close()
	replay,err := s.Run(ctx,info.InputSHA256,key)
	if err != nil || !replay.Replay || replay.Job.ID != first.Job.ID { t.Fatal(replay,err) }
	again,err := s.Result(ctx,first.Job.ID)
	if err != nil || again.ReceiptSHA256 != result.ReceiptSHA256 || !bytes.Equal(again.Document,result.Document) { t.Fatal("receipt changed",err) }
	if err := os.Remove(filepath.Join(cfg.Store,"state-provider-aws-v1","owner.binding")); err != nil { t.Fatal(err) }
	if _,err := s.List(); !errors.Is(err,operations.ErrQuarantined) { t.Fatal("missing binding did not quarantine",err) }
	if _,err := s.Run(ctx,info.InputSHA256,"aws-manager-fixture-0002"); !errors.Is(err,operations.ErrQuarantined) { t.Fatal("missing binding admitted work",err) }
	t.Log("real Docker parser with stateful AWS SDK double, exact replay and local binding quarantine passed")
}

func TestAWSActiveLoss(t *testing.T) {
	image := os.Getenv("BIBLIOMATICS_AWS_SLOW_PARSER_IMAGE")
	mount := os.Getenv("BIBLIOMATICS_AWS_MANAGER_MOUNT")
	if image == "" || mount == "" {
		t.Skip("requires disposable filesystem and slow reviewed Docker image")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "book.adoc"), []byte("= AWS active loss\n\n== Verification\n\nVerified parser.\n"), 0600); err != nil {
		t.Fatal(err)
	}
	operator := operations.OperatorConfig{Root: root, Store: filepath.Join(mount, "aws-active-store"), ImageID: image,
		Entry: "book.adoc", Inputs: []string{"book.adoc"}, AllowParse: true}
	f := newSessionFixture(64<<20, 128)
	b, ptr := sessionParts(t, f, 64<<20, 128)
	ptr.table = "arn:aws:dynamodb:us-west-2:123456789012:table/fixture"
	m, err := NewLocalManager(b, ptr, "us-west-2")
	if err != nil {
		t.Fatal(err)
	}
	info, err := m.Init(ctx, operator)
	if err != nil {
		t.Fatal(err)
	}
	s, err := m.Open(ctx, operator)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	type response struct {
		out operations.RunOutcome
		err error
	}
	finished := make(chan response, 1)
	const key = "aws-active-loss-0001"
	go func() {
		out, err := s.Run(ctx, info.InputSHA256, key)
		finished <- response{out, err}
	}()
	// Observe actual daemon running state, not just the durable running row.
	// This image is unique to the disposable acceptance workflow.
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	var container, job string
	var observationErr error
	deadline := time.NewTimer(20 * time.Second)
	defer deadline.Stop()
observe:
	for {
		select {
		case r := <-finished:
			t.Fatalf("attempt ended before active observation: %+v %v", r.out, r.err)
		case <-deadline.C:
			observationErr = errors.New("no running slow fixture observed")
			break observe
		case <-ctx.Done():
			observationErr = ctx.Err()
			break observe
		case <-ticker.C:
			raw, err := exec.CommandContext(ctx, "docker", "ps", "--no-trunc", "--filter", "ancestor="+image,
				"--filter", "label=org.booktool.restricted-parser=true", "--format", "{{.ID}} {{.Label \"org.booktool.job\"}}").Output()
			if err != nil {
				observationErr = err
				break observe
			}
			fields := strings.Fields(string(raw))
			if len(fields) == 2 && len(fields[0]) == 64 && len(fields[1]) == 32 {
				container, job = fields[0], fields[1]
				break observe
			}
			if len(fields) != 0 {
				observationErr = errors.New("ambiguous running fixture")
				break observe
			}
		}
	}
	if observationErr == nil {
		// Simulate a service outage only after the real container is running.
		// No remote mutation or read can succeed until explicit recovery.
		f.mu.Lock()
		f.offline = true
		f.mu.Unlock()
	}
	if observationErr != nil {
		cancel()
		<-finished
		t.Fatal(observationErr)
	}
	r := <-finished
	if !errors.Is(r.err, operations.ErrQuarantined) || r.out.Job.State == operations.Succeeded {
		t.Fatal("unavailable active session acknowledged success", r.out, r.err)
	}
	if _, err := s.List(); !errors.Is(err, operations.ErrQuarantined) {
		t.Fatal("unavailable owner returned state", err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	f.offline = false
	f.mu.Unlock()
	reopened, err := m.Open(ctx, operator)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	list, err := reopened.List()
	if err != nil || !list.Quarantined || len(list.Jobs) != 1 || list.Jobs[0].ID != job ||
		list.Jobs[0].ContainerID != container || list.Jobs[0].State != operations.Interrupted {
		t.Fatal("interrupted history not preserved", list, err)
	}
	inspection, err := reopened.Result(ctx, job)
	if err != nil || inspection.Status != "unavailable" || inspection.JobID != job || inspection.Receipt != nil || inspection.ReceiptSHA256 != "" || len(inspection.Document) != 0 || list.Jobs[0].EvidenceSHA256 != "" {
		t.Fatal("interrupted attempt exposed success evidence", inspection, err)
	}
	replay, err := reopened.Run(ctx, info.InputSHA256, key)
	if err != nil || !replay.Replay || replay.Job.ID != job || replay.Job.State != operations.Interrupted {
		t.Fatal("interrupted exact replay mismatch", replay, err)
	}
	if _, err := reopened.Run(ctx, info.InputSHA256, "postgres-active-loss-0002"); !errors.Is(err, operations.ErrQuarantined) {
		t.Fatal("fresh work admitted under quarantine", err)
	}
	recovered, err := reopened.Reconcile(ctx, job)
	if err != nil || recovered.Recovery == nil || !recovered.Recovery.Absent || recovered.Recovery.ContainerID != container || recovered.State != operations.Interrupted {
		t.Fatal("exact container reconciliation failed", recovered, err)
	}
	raw, err := exec.CommandContext(ctx, "docker", "ps", "-a", "--no-trunc", "--filter", "id="+container, "--format", "{{.ID}}").Output()
	if err != nil || strings.TrimSpace(string(raw)) != "" {
		t.Fatal("reconciled container still present", string(raw), err)
	}
	if _, err := reopened.Run(ctx, info.InputSHA256, "postgres-active-loss-0003"); !errors.Is(err, operations.ErrQuarantined) {
		t.Fatal("reconciliation cleared quarantine", err)
	}
	t.Log("observed running container, simulated AWS transport loss, preserved interrupted history and exact absence receipt")
}

func TestAWSRemoteResults(t *testing.T) {
	image:=os.Getenv("BIBLIOMATICS_AWS_PARSER_IMAGE")
	mount:=os.Getenv("BIBLIOMATICS_AWS_MANAGER_MOUNT")
	if image==""||mount=="" { t.Skip("requires actual Docker and disposable local filesystem") }
	ctx:=context.Background()
	root:=t.TempDir()
	if err:=os.WriteFile(filepath.Join(root,"book.adoc"),[]byte("= Remote result fixture\n\n== Verification\n\nVerified parser.\n"),0600);err!=nil { t.Fatal(err) }
	f:=newSessionFixture(64<<20,128)
	b,p:=sessionParts(t,f,64<<20,128)
	p.table="arn:aws:dynamodb:us-west-2:123456789012:table/fixture"
	m,err:=NewRemoteResultManager(b,p,"us-west-2")
	if err!=nil { t.Fatal(err) }
	cfg:=operations.OperatorConfig{Root:root,Store:filepath.Join(mount,"aws-remote-results"),ImageID:image,Entry:"book.adoc",Inputs:[]string{"book.adoc"},AllowParse:true}
	info,err:=m.Init(ctx,cfg)
	if err!=nil { t.Fatal(err) }
	s,err:=m.Open(ctx,cfg)
	if err!=nil { t.Fatal(err) }
	defer s.Close()
	const key="aws-remote-result-0001"
	first,err:=s.Run(ctx,info.InputSHA256,key)
	if err!=nil||first.Replay||first.Job.State!=operations.Succeeded { t.Fatal(first,err) }
	result,err:=s.Result(ctx,first.Job.ID)
	if err!=nil||result.Receipt==nil { t.Fatal("missing result",err) }
	if _,err:=os.Stat(filepath.Join(cfg.Store,"result-"+first.Job.ID+".json"));!os.IsNotExist(err) { t.Fatal("unexpected local result",err) }
	list,err:=m.results.Inventory(ctx,128)
	if err!=nil||len(list)!=1||list[0].JobID!=first.Job.ID { t.Fatal(list,err) }
	if err:=s.Close();err!=nil { t.Fatal(err) }
	local,err:=NewLocalManager(b,p,"us-west-2")
	if err!=nil { t.Fatal(err) }
	if other,err:=local.Open(ctx,cfg);err==nil { other.Close();t.Fatal("local-result profile opened remote store") }
	s,err=m.Open(ctx,cfg)
	if err!=nil { t.Fatal(err) }
	defer s.Close()
	replay,err:=s.Run(ctx,info.InputSHA256,key)
	if err!=nil||!replay.Replay||replay.Job.ID!=first.Job.ID { t.Fatal(replay,err) }
	again,err:=s.Result(ctx,first.Job.ID)
	if err!=nil||again.ReceiptSHA256!=result.ReceiptSHA256||!bytes.Equal(again.Document,result.Document) { t.Fatal("receipt changed",err) }
	f.mu.Lock()
	f.objects["fixture/results/"+first.Job.ID]=[]byte("corrupted")
	f.mu.Unlock()
	if _,err:=s.Result(ctx,first.Job.ID);!errors.Is(err,operations.ErrQuarantined) { t.Fatal("corruption exposed result",err) }
	if err:=s.Close();err!=nil { t.Fatal(err) }
	if other,err:=m.Open(ctx,cfg);err==nil { other.Close();t.Fatal("corrupt remote result reopened") }
	t.Log("remote immutable result, exact receipt/replay, profile refusal and corruption quarantine passed")
}

func TestAWSRemoteResultOrphan(t *testing.T) {
	image := os.Getenv("BIBLIOMATICS_AWS_PARSER_IMAGE")
	mount := os.Getenv("BIBLIOMATICS_AWS_MANAGER_MOUNT")
	if image == "" || mount == "" { t.Skip("requires actual Docker and disposable filesystem") }
	for _,fault := range []string{"object","pointer"} {
		t.Run(fault,func(t *testing.T) {
			ctx := context.Background()
			root := t.TempDir()
			if err := os.WriteFile(filepath.Join(root,"book.adoc"),[]byte("= Orphan fixture\n\n== Verification\n\nVerified parser.\n"),0600); err != nil { t.Fatal(err) }
			f := newSessionFixture(64<<20,128)
			b,p := sessionParts(t,f,64<<20,128)
			p.table = "arn:aws:dynamodb:us-west-2:123456789012:table/fixture"
			m,err := NewRemoteResultManager(b,p,"us-west-2")
			if err != nil { t.Fatal(err) }
			cfg := operations.OperatorConfig{Root:root,Store:filepath.Join(mount,"aws-orphan-"+fault),ImageID:image,Entry:"book.adoc",Inputs:[]string{"book.adoc"},AllowParse:true}
			info,err := m.Init(ctx,cfg)
			if err != nil { t.Fatal(err) }
			s,err := m.Open(ctx,cfg)
			if err != nil { t.Fatal(err) }
			defer s.Close()
			f.mu.Lock()
			f.resultFault=fault
			f.mu.Unlock()
			const key="aws-orphan-result-0001"
			out,err := s.Run(ctx,info.InputSHA256,key)
			if !errors.Is(err,operations.ErrQuarantined)||out.Job.State==operations.Succeeded { t.Fatal("uncertain result acknowledged success",out,err) }
			if err:=s.Close();err!=nil { t.Fatal(err) }
			f.mu.Lock()
			f.resultFault=""
			f.pointerFault=""
			f.mu.Unlock()
			inventory,err:=m.results.Inventory(ctx,128)
			if err!=nil||len(inventory)!=1 { t.Fatal("orphan not retained",inventory,err) }
			id:=inventory[0].JobID
			usage,err:=b.Usage(ctx)
			if err!=nil||usage.ChargedBytes<uint64(inventory[0].Size) { t.Fatal("orphan not charged",usage,err) }
			s,err=m.Open(ctx,cfg)
			if err!=nil { t.Fatal(err) }
			defer s.Close()
			list,err:=s.List()
			if err!=nil||!list.Quarantined||len(list.Jobs)!=1||list.Jobs[0].ID!=id||list.Jobs[0].State!=operations.Interrupted { t.Fatal(list,err) }
			inspection,err:=s.Result(ctx,id)
			if err!=nil||inspection.Status!="unavailable"||inspection.Receipt!=nil||inspection.ReceiptSHA256!=""||len(inspection.Document)!=0 { t.Fatal("orphan exposed success",inspection,err) }
			replay,err:=s.Run(ctx,info.InputSHA256,key)
			if err!=nil||!replay.Replay||replay.Job.ID!=id||replay.Job.State!=operations.Interrupted { t.Fatal(replay,err) }
			if _,err:=s.Run(ctx,info.InputSHA256,"aws-orphan-result-0002");!errors.Is(err,operations.ErrQuarantined) { t.Fatal("fresh work admitted",err) }
			after,err:=m.results.Inventory(ctx,128)
			if err!=nil||len(after)!=1||after[0]!=inventory[0] { t.Fatal("orphan deleted or changed",after,err) }
			t.Log("charged orphan retained, exact interrupted replay, no success evidence")
		})
	}
}

func TestAWSFilesystemMigration(t *testing.T) {
	t.Run("cutover",func(t *testing.T){testAWSFilesystemMigration(t,false)})
	t.Run("resume",func(t *testing.T){testAWSFilesystemMigration(t,true)})
}

func testAWSFilesystemMigration(t *testing.T,resume bool) {
	image:=os.Getenv("BIBLIOMATICS_AWS_PARSER_IMAGE")
	mount:=os.Getenv("BIBLIOMATICS_AWS_MANAGER_MOUNT")
	if image==""||mount=="" {t.Skip("requires actual Docker and disposable local filesystem")}
	ctx:=context.Background()
	root:=t.TempDir()
	if err:=os.WriteFile(filepath.Join(root,"book.adoc"),[]byte("= Migration fixture\n\n== Verification\n\nVerified parser.\n"),0600);err!=nil{t.Fatal(err)}
	source:=operations.OperatorConfig{Root:root,Store:filepath.Join(t.TempDir(),"source"),ImageID:image,Entry:"book.adoc",Inputs:[]string{"book.adoc"},AllowParse:true}
	stage:=filepath.Join(mount,"aws-migration-"+filepath.Base(t.Name()))
	dest:=source
	dest.Store=stage+".aws"
	f:=newSessionFixture(64<<20,128)
	b,p:=sessionParts(t,f,64<<20,128)
	p.table="arn:aws:dynamodb:us-west-2:123456789012:table/fixture"
	m,err:=NewLocalManager(b,p,"us-west-2")
	if err!=nil{t.Fatal(err)}
	info,err:=operations.InitOperator(ctx,source)
	if err!=nil{t.Fatal(err)}
	owner,err:=operations.OpenOperator(source)
	if err!=nil{t.Fatal(err)}
	defer owner.Close()
	const key="aws-migration-fixture-0001"
	first,err:=owner.Run(ctx,info.InputSHA256,key)
	if err!=nil||first.Replay||first.Job.State!=operations.Succeeded{t.Fatal(first,err)}
	result,err:=owner.Result(ctx,first.Job.ID)
	if err!=nil||result.Receipt==nil{t.Fatal(result,err)}
	history,err:=owner.List()
	if err!=nil{t.Fatal(err)}
	if err:=m.MigrateFilesystem(ctx,source,dest,stage);err==nil{t.Fatal("active owner migrated")}
	if err:=owner.Close();err!=nil{t.Fatal(err)}
	if resume {
		calls:=0
		seed:=func(ctx context.Context,_ string,g persistence.Generation)error{return seedMigration(ctx,b,p,g)}
		failSecond:=func(ctx context.Context,dir string,create bool)(persistence.Session,error){
			calls++
			if calls==2{return nil,errors.New("post-retirement verification fault")}
			return m.factory(ctx,dir,create)
		}
		if err:=operations.MigrateExperimentalAWS(ctx,source,dest,stage,m.deployment,seed,failSecond);!errors.Is(err,operations.ErrQuarantined)||calls!=2{t.Fatal(calls,err)}
		if err:=m.ResumeFilesystemActivation(ctx,source,dest,stage);err!=nil{t.Fatal(err)}
	}else if err:=m.MigrateFilesystem(ctx,source,dest,stage);err!=nil{t.Fatal(err)}
	if err:=m.ResumeFilesystemActivation(ctx,source,dest,stage);err==nil{t.Fatal("published lock resumed")}
	if other,err:=operations.OpenOperator(source);err==nil{other.Close();t.Fatal("retired source opened")}
	if other,err:=operations.OpenOperator(dest);err==nil{other.Close();t.Fatal("wrong provider opened")}
	s,err:=m.Open(ctx,dest)
	if err!=nil{t.Fatal(err)}
	defer s.Close()
	after,err:=s.List()
	if err!=nil{t.Fatal(err)}
	oldJSON,_:=json.Marshal(history)
	newJSON,_:=json.Marshal(after)
	if !bytes.Equal(oldJSON,newJSON){t.Fatal("history changed")}
	replay,err:=s.Run(ctx,info.InputSHA256,key)
	if err!=nil||!replay.Replay||replay.Job.ID!=first.Job.ID{t.Fatal(replay,err)}
	again,err:=s.Result(ctx,first.Job.ID)
	if err!=nil||again.ReceiptSHA256!=result.ReceiptSHA256||!bytes.Equal(again.Document,result.Document){t.Fatal("receipt changed",err)}
	next,err:=s.Run(ctx,info.InputSHA256,"aws-migration-fixture-0002")
	if err!=nil||next.Replay||next.Job.State!=operations.Succeeded{t.Fatal(next,err)}
	if err:=m.MigrateFilesystem(ctx,source,dest,stage);err==nil{t.Fatal("second cutover accepted")}
	t.Log("AWS SDK-double historical migration preserved exact history, receipt, replay and fresh execution")
}
