package export

import (
	"context"
	"fmt"
	"io"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/feature/s3/transfermanager"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

// S3 stores files in a bucket of Amazon S3 or of S3-compatible object storage.
type S3 struct {
	client   *s3.Client
	uploader *transfermanager.Client
	bucket   string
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
	return &S3{client: client, uploader: uploader, bucket: bucket}, nil
}

// Put stores what body reads as the object key.
func (s *S3) Put(ctx context.Context, key string, body io.Reader) error {
	_, err := s.uploader.UploadObject(ctx, &transfermanager.UploadObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key), Body: body})
	return err
}

// Open returns a reader of the object key, which sends one request per read, and the size of the object.
func (s *S3) Open(ctx context.Context, key string) (io.ReaderAt, int64, error) {
	head, err := s.client.HeadObject(ctx, &s3.HeadObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key)})
	if err != nil {
		return nil, 0, err
	}
	size := aws.ToInt64(head.ContentLength)
	return &objectReader{ctx: ctx, storage: s, key: key, size: size}, size, nil
}

// objectReader reads ranges of an object.
type objectReader struct {
	// ctx is here because ReadAt of io.ReaderAt takes none.
	ctx     context.Context
	storage *S3
	key     string
	size    int64
}

// ReadAt implements io.ReaderAt.
func (r *objectReader) ReadAt(p []byte, off int64) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if off >= r.size {
		return 0, io.EOF
	}
	n := min(int64(len(p)), r.size-off)
	object, err := r.storage.client.GetObject(r.ctx, &s3.GetObjectInput{
		Bucket: aws.String(r.storage.bucket), Key: aws.String(r.key), Range: aws.String(fmt.Sprintf("bytes=%d-%d", off, off+n-1)),
	})
	if err != nil {
		return 0, err
	}
	defer object.Body.Close()
	read, err := io.ReadFull(object.Body, p[:n])
	if err == nil && n < int64(len(p)) {
		err = io.EOF
	}
	return read, err
}
