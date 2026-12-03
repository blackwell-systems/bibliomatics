//go:build linux

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLauncherExplicitSelection(t *testing.T) {
	t.Setenv("BIBLIOMATICS_AWS_EXPERIMENTAL","")
	t.Setenv("AWS_SECRET_ACCESS_KEY","private-fixture")
	root:=t.TempDir()
	store:=filepath.Join(t.TempDir(),"store")
	if err:=os.WriteFile(filepath.Join(root,"book.adoc"),[]byte("= Fixture\n"),0600);err!=nil { t.Fatal(err) }
	base:=[]string{"jobs","init","--root",root,"--store",store,"--image-id","sha256:"+strings.Repeat("b",64),"--entry","book.adoc","--input","book.adoc","--allow","parse"}
	for _,tc:=range []struct{extra []string;code int}{
		{nil,2},{[]string{"--state-provider","sqlite"},2},
		{[]string{"--state-provider","aws","--backend","podman"},2},
		{[]string{"--state-provider","aws"},1},
	}{
		var out,errs bytes.Buffer
		if code:=run(append(append([]string(nil),base...),tc.extra...),&out,&errs);code!=tc.code||out.Len()!=0||strings.Contains(errs.String(),"private-fixture"){t.Fatal(tc,code,out.String(),errs.String())}
		if _,err:=os.Lstat(store);!os.IsNotExist(err){t.Fatal("refused invocation created store",err)}
	}
	var out,errs bytes.Buffer
	if code:=run([]string{"jobs","run","--help"},&out,&errs);code!=0||!strings.Contains(errs.String(),"state-provider"){t.Fatal(code,out.String(),errs.String())}
}

func TestLauncherTrustedConfiguration(t *testing.T) {
	for key,value:=range map[string]string{
		"BIBLIOMATICS_AWS_EXPERIMENTAL":"local-owner-only","AWS_REGION":"us-west-2","BIBLIOMATICS_AWS_ACCOUNT":"123456789012",
		"BIBLIOMATICS_AWS_BUCKET":"fixture-bucket","BIBLIOMATICS_AWS_TABLE_ARN":"arn:aws:dynamodb:us-west-2:123456789012:table/fixture",
		"BIBLIOMATICS_AWS_SCOPE":"fixture","BIBLIOMATICS_AWS_OWNER":strings.Repeat("a",64),"BIBLIOMATICS_AWS_BUDGET_BYTES":"16777216",
		"BIBLIOMATICS_AWS_BUDGET_OBJECTS":"128","AWS_ACCESS_KEY_ID":"fixture","AWS_SECRET_ACCESS_KEY":"fixture","AWS_SESSION_TOKEN":"fixture",
		"AWS_ENDPOINT_URL":"","AWS_ENDPOINT_URL_S3":"","AWS_ENDPOINT_URL_DYNAMODB":"","AWS_CA_BUNDLE":"","AWS_USE_FIPS_ENDPOINT":"","AWS_USE_DUALSTACK_ENDPOINT":"",
	}{t.Setenv(key,value)}
	for _,profile:=range []string{"local","s3"}{
		t.Setenv("BIBLIOMATICS_AWS_RESULTS",profile)
		init,open,err:=load()
		if err!=nil||init==nil||open==nil {t.Fatal("valid profile rejected",err)}
	}
	t.Setenv("AWS_ENDPOINT_URL_S3","http://localhost:1234")
	if _,_,err:=load();err==nil {t.Fatal("endpoint override accepted")}
}
