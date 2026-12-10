package main

import (
"context"
"fmt"
"log"
"os"

"github.com/aws/aws-sdk-go-v2/aws"
"github.com/aws/aws-sdk-go-v2/config"
"github.com/aws/aws-sdk-go-v2/service/s3"
)

func main() {
ctx := context.Background()

bucket := os.Getenv("MEDIA_S3_BUCKET")
region := os.Getenv("AWS_REGION")

if bucket == "" || region == "" {
log.Fatal("MEDIA_S3_BUCKET or AWS_REGION is not configured")
}

cfg, err := config.LoadDefaultConfig(
ctx,
config.WithRegion(region),
)
if err != nil {
log.Fatal(err)
}

client := s3.NewFromConfig(cfg)

result, err := client.GetBucketVersioning(
ctx,
&s3.GetBucketVersioningInput{
Bucket: aws.String(bucket),
},
)
if err != nil {
log.Fatal(err)
}

if result.Status == "" {
fmt.Println("Bucket versioning: DISABLED")
} else {
fmt.Println("Bucket versioning:", result.Status)
}
}
