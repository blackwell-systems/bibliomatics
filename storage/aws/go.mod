module github.com/blackwell-systems/bibliomatics/storage/aws

go 1.27.4

require (
 github.com/blackwell-systems/bibliomatics v0.0.0
 github.com/aws/aws-sdk-go-v2 v1.49.0
 github.com/aws/aws-sdk-go-v2/service/dynamodb v1.74.4
 github.com/aws/aws-sdk-go-v2/service/s3 v1.117.1
)

replace github.com/blackwell-systems/bibliomatics => ../..
