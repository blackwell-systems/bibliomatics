package cloudstorage

import (
	"context"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/blackwell-systems/bibliomatics/internal/persistence"
)

// The result profile requires ListObjectsV2 on the same trusted S3 client.
// Only general-purpose buckets with strongly consistent current object
// listings are supported. Versions, delete markers and billing are not
// represented by this inventory; deployment policy must prohibit mutation.
type resultLister interface {
	ListObjectsV2(context.Context, *s3.ListObjectsV2Input, ...func(*s3.Options)) (*s3.ListObjectsV2Output, error)
}

type remoteResults struct {
	bounded *BudgetedObjects
	lister resultLister
}

var _ persistence.ResultStore = (*remoteResults)(nil)

func newRemoteResults(b *BudgetedObjects) (*remoteResults, error) {
	if b == nil || b.objects == nil {
		return nil, persistence.ErrInvalid
	}
	lister, ok := b.objects.client.(resultLister)
	if !ok {
		return nil, persistence.ErrInvalid
	}
	return &remoteResults{bounded:b,lister:lister},nil
}

func (r *remoteResults) Inventory(ctx context.Context, limit int) ([]persistence.ResultObject,error) {
	if limit < 1 || limit > 999 {
		return nil,persistence.ErrInvalid
	}
	o := r.bounded.objects
	prefix := o.scope+"/results/"
	ctx,cancel := context.WithTimeout(ctx,30*time.Second)
	defer cancel()
	out,err := r.lister.ListObjectsV2(ctx,&s3.ListObjectsV2Input{
		Bucket:aws.String(o.bucket), ExpectedBucketOwner:aws.String(o.account),
		Prefix:aws.String(prefix), MaxKeys:aws.Int32(int32(limit+1)),
	})
	if err != nil { return nil,err }
	if out == nil || out.IsTruncated == nil || *out.IsTruncated || aws.ToString(out.NextContinuationToken) != "" ||
		out.KeyCount == nil || int(*out.KeyCount) != len(out.Contents) || len(out.Contents)>limit || len(out.CommonPrefixes)!=0 {
		return nil,persistence.ErrInvalid
	}
	seen:=make(map[string]bool)
	result:=make([]persistence.ResultObject,0,len(out.Contents))
	for _,entry:=range out.Contents {
		id,ok:=strings.CutPrefix(aws.ToString(entry.Key),prefix)
		if !ok || !jobPattern.MatchString(id) || seen[id] || entry.Size==nil || *entry.Size<=0 || *entry.Size>persistence.MaxArtifactBytes {
			return nil,persistence.ErrInvalid
		}
		seen[id]=true
		result=append(result,persistence.ResultObject{JobID:id,Size:*entry.Size})
	}
	return result,nil
}

func (r *remoteResults) ReadResult(ctx context.Context,id string) ([]byte,error) {
	if !jobPattern.MatchString(id) { return nil,persistence.ErrInvalid }
	return r.bounded.Read(ctx,r.bounded.objects.scope+"/results/"+id,persistence.MaxArtifactBytes)
}

func (r *remoteResults) PublishResult(ctx context.Context,id string,raw []byte) (persistence.Outcome,error) {
	_,out,err:=persistence.PublishArtifact(ctx,r.bounded,r.bounded.objects.scope,id,raw)
	return out,err
}

type remoteResultSession struct {
	*GenerationSession
	results *remoteResults
}

var _ persistence.ResultSession = (*remoteResultSession)(nil)

func (s *remoteResultSession) Results() persistence.ResultStore { return s.results }
