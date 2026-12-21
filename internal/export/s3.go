package export

import (
	"context"
	"io"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/feature/s3/transfermanager"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

// S3 stores files in a bucket of Amazon S3 or of S3-compatible object storage.
type S3 struct {
	client *transfermanager.Client
	bucket string
}

// NewS3 returns the storage of bucket. endpoint is the URL of S3-compatible object storage, or empty for Amazon S3.
// It reads the region and the credentials in the standard ways of AWS, such as AWS_REGION and the IAM role of the task.
func NewS3(ctx context.Context, bucket, endpoint string) (*S3, error) {
	cfg, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		return nil, err
	}
	client := s3.NewFromConfig(cfg, func(o *s3.Options) {
		if endpoint == "" {
			return
		}
		o.BaseEndpoint = aws.String(endpoint)
		// Not every S3-compatible service supports buckets as host names, or the checksums that the SDK adds by default.
		o.UsePathStyle = true
		o.RequestChecksumCalculation = aws.RequestChecksumCalculationWhenRequired
		o.ResponseChecksumValidation = aws.ResponseChecksumValidationWhenRequired
	})
	// The transfer manager uploads a large file in parts, without knowing its size in advance. It adds checksums of its own by default.
	uploader := transfermanager.New(client, func(o *transfermanager.Options) {
		if endpoint != "" {
			o.RequestChecksumCalculation = aws.RequestChecksumCalculationWhenRequired
		}
	})
	return &S3{client: uploader, bucket: bucket}, nil
}

// Put stores what body reads as the object key.
func (s *S3) Put(ctx context.Context, key string, body io.Reader) error {
	_, err := s.client.UploadObject(ctx, &transfermanager.UploadObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key), Body: body})
	return err
}
