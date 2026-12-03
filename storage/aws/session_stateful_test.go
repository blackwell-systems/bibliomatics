package cloudstorage

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"sort"
	"sync"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	dtypes "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	stypes "github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/blackwell-systems/bibliomatics/internal/persistence"
)

// Stateful SDK double, not an AWS emulator. Models only the two reviewed
// conditional updates and immutable object operations; native tests are separate.
type sessionFixture struct {
	mu sync.Mutex
	row map[string]dtypes.AttributeValue
	objects map[string][]byte
	puts, pointerWrites int
	pointerFault string
	budgetFault bool
	objectFault bool
	offline bool
	resultFault string
}

func newSessionFixture(limit, count uint64) *sessionFixture {
	return &sessionFixture{
		row: map[string]dtypes.AttributeValue{
			"scope": str("fixture"), "owner": str(strings.Repeat("a",64)),
			"budget_bytes": number(limit), "budget_objects": number(count),
			"charged_bytes": number(0), "charged_objects": number(0),
		},
		objects: make(map[string][]byte),
	}
}

func (f *sessionFixture) GetItem(_ context.Context, in *dynamodb.GetItemInput, _ ...func(*dynamodb.Options)) (*dynamodb.GetItemOutput, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.offline { return nil, context.DeadlineExceeded }
	if !aws.ToBool(in.ConsistentRead) || field(in.Key,"scope") != "fixture" {
		return nil, errors.New("non-authoritative read")
	}
	row := make(map[string]dtypes.AttributeValue)
	for k,v := range f.row { row[k]=v }
	return &dynamodb.GetItemOutput{Item:row}, nil
}

func (f *sessionFixture) UpdateItem(_ context.Context, in *dynamodb.UpdateItemInput, options ...func(*dynamodb.Options)) (*dynamodb.UpdateItemOutput,error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.offline { return nil, context.DeadlineExceeded }
	var opts dynamodb.Options
	for _, option := range options { option(&opts) }
	if opts.Retryer == nil || opts.Retryer.MaxAttempts() != 1 { return nil, errors.New("mutation retries enabled") }
	v := in.ExpressionAttributeValues
	deny := apiError("ConditionalCheckFailedException")
	if field(v,":owner") != field(f.row,"owner") || field(in.Key,"scope") != "fixture" { return nil, deny }
	n := func(m map[string]dtypes.AttributeValue, k string) uint64 {
		val, err := numeric(m,k)
		if err != nil { panic("invalid fixture number: "+k) }
		return val
	}
	switch aws.ToString(in.UpdateExpression) {
	case "SET #cb = #cb + :size, #cc = #cc + :one":
		if n(f.row,"budget_bytes") != n(v,":limitb") || n(f.row,"budget_objects") != n(v,":limitc") ||
			n(f.row,"charged_bytes") > n(v,":remainingb") || n(f.row,"charged_objects") > n(v,":remainingc") { return nil, deny }
		f.row["charged_bytes"] = number(n(f.row,"charged_bytes")+n(v,":size"))
		f.row["charged_objects"] = number(n(f.row,"charged_objects")+n(v,":one"))
		if f.budgetFault { return nil, context.DeadlineExceeded }
	case "SET #r = :r, #c = :c, #d = :d, #k = :k, #s = :s":
		f.pointerWrites++
		if _, exists := v[":oldr"]; exists {
			if n(f.row,"revision") != n(v,":oldr") || field(f.row,"config") != field(v,":oldc") || field(f.row,"digest") != field(v,":oldd") { return nil, deny }
		} else if _, exists := f.row["revision"]; exists { return nil, deny }
		if f.pointerFault == "before" { return nil, context.DeadlineExceeded }
		if f.pointerFault == "refuse" { return nil, deny }
		for k, key := range map[string]string{"revision":":r","config":":c","digest":":d","payload_key":":k","payload_size":":s"} { f.row[k]=v[key] }
		if f.pointerFault == "after" { return nil, context.DeadlineExceeded }
	default: return nil, errors.New("unexpected update")
	}
	return &dynamodb.UpdateItemOutput{},nil
}

func (f *sessionFixture) PutObject(_ context.Context, in *s3.PutObjectInput, options ...func(*s3.Options)) (*s3.PutObjectOutput,error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.offline { return nil, context.DeadlineExceeded }
	var opts s3.Options
	for _, option := range options { option(&opts) }
	if opts.Retryer == nil || opts.Retryer.MaxAttempts() != 1 || aws.ToString(in.IfNoneMatch) != "*" { return nil, errors.New("unsafe put") }
	f.puts++
	k := aws.ToString(in.Key)
	if _,exists := f.objects[k]; exists { return nil, apiError("PreconditionFailed") }
	raw, err := io.ReadAll(in.Body)
	if err != nil { return nil,err }
	f.objects[k] = raw
	if strings.HasPrefix(k,"fixture/results/") {
		switch f.resultFault {
		case "object": return nil,context.DeadlineExceeded
		case "pointer": f.pointerFault="before"
		}
	}
	if f.objectFault { return nil,context.DeadlineExceeded }
	return &s3.PutObjectOutput{},nil
}

func (f *sessionFixture) GetObject(_ context.Context, in *s3.GetObjectInput, _ ...func(*s3.Options)) (*s3.GetObjectOutput,error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.offline { return nil, context.DeadlineExceeded }
	raw,ok := f.objects[aws.ToString(in.Key)]
	if !ok { return nil,apiError("NoSuchKey") }
	return &s3.GetObjectOutput{Body:io.NopCloser(bytes.NewReader(append([]byte(nil),raw...))),ContentLength:aws.Int64(int64(len(raw)))},nil
}

func sessionParts(t *testing.T, f *sessionFixture, limit,count uint64) (*BudgetedObjects,*Pointers) {
	t.Helper()
	o,err := NewObjects(f,"fixture-bucket","123456789012","fixture")
	if err != nil { t.Fatal(err) }
	p,err := NewPointers(f,"fixture-table","fixture",strings.Repeat("a",64))
	if err != nil { t.Fatal(err) }
	b,err := NewBudgetedObjects(o,p,limit,count)
	if err != nil { t.Fatal(err) }
	return b,p
}

func sessionGeneration(t *testing.T, revision uint64, raw string) persistence.Generation {
	t.Helper()
	g,err := persistence.NewGeneration(revision,strings.Repeat("b",64),[]byte(raw))
	if err != nil { t.Fatal(err) }
	return g
}

func TestStatefulSessionRoundTripAndBudget(t *testing.T) {
	ctx := context.Background()
	f := newSessionFixture(12,3)
	b,p := sessionParts(t,f,12,3)
	s,err := OpenGenerationSession(ctx,b,p,true)
	if err != nil { t.Fatal(err) }
	if _,err := s.Load(ctx); !errors.Is(err,persistence.ErrAbsent) { t.Fatal(err) }
	g1,g2 := sessionGeneration(t,1,"one"),sessionGeneration(t,2,"two")
	if out,err := s.CompareAndCommit(ctx,persistence.Identity{},g1); out != persistence.Committed || err != nil { t.Fatal(out,err) }
	if out,err := s.CompareAndCommit(ctx,g1.Identity,g2); out != persistence.Committed || err != nil { t.Fatal(out,err) }
	job := strings.Repeat("c",32)
	if _,out,err := persistence.PublishArtifact(ctx,b,"fixture",job,[]byte("result")); out != persistence.Committed || err != nil { t.Fatal(out,err) }
	if err := s.Close(); err != nil { t.Fatal(err) }
	if _,err := s.Load(ctx); !errors.Is(err,persistence.ErrClosed) { t.Fatal(err) }
	if _,err := OpenGenerationSession(ctx,b,p,true); !errors.Is(err,persistence.ErrConflict) { t.Fatal(err) }
	s,err = OpenGenerationSession(ctx,b,p,false)
	if err != nil { t.Fatal(err) }
	defer s.Close()
	got,err := s.Load(ctx)
	if err != nil || got.Identity != g2.Identity || !bytes.Equal(got.Bytes,g2.Bytes) { t.Fatal(got,err) }
	u,err := b.Usage(ctx)
	if err != nil || u.ChargedBytes != 12 || u.ChargedObjects != 3 { t.Fatal(u,err) }
	g3 := sessionGeneration(t,3,"three")
	if out,err := s.CompareAndCommit(ctx,g2.Identity,g3); out != persistence.Refused || !errors.Is(err,persistence.ErrConflict) { t.Fatal(out,err) }
	if f.puts != 3 || f.pointerWrites != 2 { t.Fatal("exhaustion reached S3 or pointer") }
	if _,err := s.Load(ctx); !errors.Is(err,persistence.ErrUnknown) { t.Fatal("refusal did not stop session",err) }
}

func TestStatefulSessionFaults(t *testing.T) {
	for _,mode := range []string{"before","after","refuse","budget","object"} {
		t.Run(mode,func(t *testing.T) {
			ctx := context.Background()
			f := newSessionFixture(100,10)
			b,p := sessionParts(t,f,100,10)
			s,err := OpenGenerationSession(ctx,b,p,true)
			if err != nil { t.Fatal(err) }
			g1,g2 := sessionGeneration(t,1,"one"),sessionGeneration(t,2,"two")
			if out,err := s.CompareAndCommit(ctx,persistence.Identity{},g1); out != persistence.Committed || err != nil { t.Fatal(out,err) }
			switch mode { case "budget": f.budgetFault=true; case "object": f.objectFault=true; default: f.pointerFault=mode }
			out,err := s.CompareAndCommit(ctx,g1.Identity,g2)
			want := persistence.Unknown
			if mode == "refuse" { want=persistence.Refused }
			if out != want || err == nil { t.Fatal(out,err) }
			puts,writes := f.puts,f.pointerWrites
			if _,err := s.Load(ctx); !errors.Is(err,persistence.ErrUnknown) { t.Fatal("session not poisoned",err) }
			if out,err := s.CompareAndCommit(ctx,g1.Identity,g2); out != persistence.Unknown || !errors.Is(err,persistence.ErrUnknown) { t.Fatal(out,err) }
			if f.puts != puts || f.pointerWrites != writes { t.Fatal("poisoned session mutated") }
			if mode == "budget" && (puts != 1 || writes != 1) { t.Fatal("ambiguous charge reached S3") }
			if mode == "object" && writes != 1 { t.Fatal("ambiguous object reached pointer") }
			u,err := b.Usage(ctx)
			if err != nil || u.ChargedBytes != 6 || u.ChargedObjects != 2 { t.Fatal("lost charge",u,err) }
			s.Close()
			f.pointerFault=""; f.budgetFault=false; f.objectFault=false
			// Fresh observation under the fixture's assumed exclusive custody.
			s,err = OpenGenerationSession(ctx,b,p,false)
			if err != nil { t.Fatal(err) }
			defer s.Close()
			got,err := s.Load(ctx)
			expected := g1
			if mode == "after" { expected=g2 }
			if err != nil || got.Identity != expected.Identity { t.Fatal(got,err) }
			if mode != "budget" && len(f.objects)!=2 { t.Fatal("orphan or committed payload lost") }
		})
	}
}

func TestStatefulBudgetConcurrentAndInvalid(t *testing.T) {
	ctx := context.Background()
	f := newSessionFixture(10,3)
	b,p := sessionParts(t,f,10,3)
	var wg sync.WaitGroup
	results := make(chan persistence.Outcome,8)
	for i:=0;i<8;i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			job := strings.Repeat(string(rune('a'+i%6)),31)+string(rune('0'+i))
			_,out,_ := persistence.PublishArtifact(ctx,b,"fixture",job,[]byte("abc"))
			results <- out
		}(i)
	}
	wg.Wait()
	close(results)
	successes:=0
	for out := range results { if out==persistence.Committed { successes++ } else if out!=persistence.Refused { t.Fatal(out) } }
	u,err:=b.Usage(ctx)
	if err!=nil || successes!=3 || f.puts!=3 || u.ChargedBytes!=9 || u.ChargedObjects!=3 { t.Fatal(successes,u,err) }
	f.row["charged_bytes"]=&dtypes.AttributeValueMemberN{Value:"1.5"}
	if _,err := OpenGenerationSession(ctx,b,p,true); !errors.Is(err,persistence.ErrInvalid) { t.Fatal("fractional budget accepted",err) }
}

func (f *sessionFixture) ListObjectsV2(_ context.Context,in *s3.ListObjectsV2Input,_ ...func(*s3.Options)) (*s3.ListObjectsV2Output,error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.offline { return nil,context.DeadlineExceeded }
	if aws.ToString(in.ExpectedBucketOwner)!="123456789012" || aws.ToString(in.Prefix)!="fixture/results/" || in.MaxKeys==nil { return nil,errors.New("unsafe listing") }
	var keys []string
	for k:=range f.objects { if strings.HasPrefix(k,aws.ToString(in.Prefix)) { keys=append(keys,k) } }
	sort.Strings(keys)
	limit:=int(*in.MaxKeys)
	truncated:=len(keys)>limit
	if truncated { keys=keys[:limit] }
	out:=&s3.ListObjectsV2Output{IsTruncated:aws.Bool(truncated),KeyCount:aws.Int32(int32(len(keys)))}
	for _,key:=range keys { out.Contents=append(out.Contents,stypes.Object{Key:aws.String(key),Size:aws.Int64(int64(len(f.objects[key])))}) }
	return out,nil
}
