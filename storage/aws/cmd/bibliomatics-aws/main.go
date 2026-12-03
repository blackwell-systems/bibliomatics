//go:build linux

package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/blackwell-systems/bibliomatics/internal/operations"
	"github.com/blackwell-systems/bibliomatics/internal/operatorcli"
	cloudstorage "github.com/blackwell-systems/bibliomatics/storage/aws"
)

type initFunc = func(context.Context, operations.OperatorConfig) (operations.StoreInfo,error)
type openFunc = func(context.Context, operations.OperatorConfig) (*operations.OperatorSession,error)

var regionPattern=regexp.MustCompile(`^[a-z]{2}(-[a-z0-9]+)+-[0-9]+$`)
var accountPattern=regexp.MustCompile(`^[0-9]{12}$`)
var bucketPattern=regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$`)

func load() (initFunc,openFunc,error) {
	m,err:=loadManager()
	if err!=nil {return nil,nil,err}
	return m.Init,m.Open,nil
}

func loadManager() (*cloudstorage.LocalManager,error) {
	region:=os.Getenv("AWS_REGION")
	account:=os.Getenv("BIBLIOMATICS_AWS_ACCOUNT")
	bucket:=os.Getenv("BIBLIOMATICS_AWS_BUCKET")
	table:=os.Getenv("BIBLIOMATICS_AWS_TABLE_ARN")
	scope:=os.Getenv("BIBLIOMATICS_AWS_SCOPE")
	owner:=os.Getenv("BIBLIOMATICS_AWS_OWNER")
	profile:=os.Getenv("BIBLIOMATICS_AWS_RESULTS")
	byteLimit,e1:=strconv.ParseUint(os.Getenv("BIBLIOMATICS_AWS_BUDGET_BYTES"),10,64)
	objectLimit,e2:=strconv.ParseUint(os.Getenv("BIBLIOMATICS_AWS_BUDGET_OBJECTS"),10,64)
	if !regionPattern.MatchString(region)||!accountPattern.MatchString(account)||!bucketPattern.MatchString(bucket)||
		!strings.HasPrefix(table,"arn:aws:dynamodb:"+region+":"+account+":table/")||e1!=nil||e2!=nil||
		(profile!="local"&&profile!="s3")||os.Getenv("BIBLIOMATICS_AWS_EXPERIMENTAL")!="local-owner-only" {
		return nil,operations.ErrInvalid
	}
	for _,key:=range []string{"AWS_ENDPOINT_URL","AWS_ENDPOINT_URL_S3","AWS_ENDPOINT_URL_DYNAMODB","AWS_CA_BUNDLE","AWS_USE_FIPS_ENDPOINT","AWS_USE_DUALSTACK_ENDPOINT"} {
		if os.Getenv(key)!="" { return nil,operations.ErrDenied }
	}
	access,secret,token:=os.Getenv("AWS_ACCESS_KEY_ID"),os.Getenv("AWS_SECRET_ACCESS_KEY"),os.Getenv("AWS_SESSION_TOKEN")
	if access==""||secret==""||token=="" { return nil,operations.ErrDenied }
	cfg:=aws.Config{Region:region,Credentials:aws.CredentialsProviderFunc(func(context.Context)(aws.Credentials,error){
		return aws.Credentials{AccessKeyID:access,SecretAccessKey:secret,SessionToken:token,Source:"explicit restricted local owner"},nil
	})}
	o,err:=cloudstorage.NewObjects(s3.NewFromConfig(cfg),bucket,account,scope)
	if err!=nil { return nil,operations.ErrInvalid }
	p,err:=cloudstorage.NewPointers(dynamodb.NewFromConfig(cfg),table,scope,owner)
	if err!=nil { return nil,operations.ErrInvalid }
	b,err:=cloudstorage.NewBudgetedObjects(o,p,byteLimit,objectLimit)
	if err!=nil { return nil,operations.ErrInvalid }
	var m *cloudstorage.LocalManager
	if profile=="local" { m,err=cloudstorage.NewLocalManager(b,p,region) } else { m,err=cloudstorage.NewRemoteResultManager(b,p,region) }
	if err!=nil { return nil,operations.ErrDenied }
	return m,nil
}

func run(args []string,out,errOut io.Writer)int {
	if len(args)==0 { fmt.Fprintln(errOut,"Usage: bibliomatics-aws <jobs|migrate> [options]"); return 2 }
	switch args[0] {
	case "help","--help","-h": return operatorcli.RunAWS([]string{"--help"},out,errOut,load)
	case "jobs": return operatorcli.RunAWS(args[1:],out,errOut,load)
	case "migrate": return operatorcli.RunRemoteMigration(args[1:],out,errOut,"aws",migrate)
	default: fmt.Fprintln(errOut,"bibliomatics-aws: only experimental jobs and offline migration are available"); return 2
	}
}

func main(){os.Exit(run(os.Args[1:],os.Stdout,os.Stderr))}

func migrate(ctx context.Context,source,destination operations.OperatorConfig,stage string,resume bool)error {
	m,err:=loadManager()
	if err!=nil{return err}
	if resume{return m.ResumeFilesystemActivation(ctx,source,destination,stage)}
	return m.MigrateFilesystem(ctx,source,destination,stage)
}
