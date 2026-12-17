package kycstorage

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

// DownloadURLTTL is how long a document link works. It only has to last long
// enough for an admin's browser to open it.
const DownloadURLTTL = 2 * time.Minute

type GetObjectPresigner interface {
	PresignGetObject(
		ctx context.Context,
		input *s3.GetObjectInput,
		opts ...func(*s3.PresignOptions),
	) (*v4.PresignedHTTPRequest, error)
}

type S3DownloadSigner struct {
	presigner GetObjectPresigner
	bucket    string
	now       func() time.Time
}

func NewS3DownloadSigner(
	presigner GetObjectPresigner,
	bucket string,
) (*S3DownloadSigner, error) {
	bucket = strings.TrimSpace(bucket)

	if presigner == nil || bucket == "" {
		return nil, ErrNotConfigured
	}

	return &S3DownloadSigner{
		presigner: presigner,
		bucket:    bucket,
		now:       time.Now,
	}, nil
}

// CreateDownloadLink signs a link to the exact version of the document that
// was checked when it was uploaded.
func (s *S3DownloadSigner) CreateDownloadLink(
	ctx context.Context,
	record UploadRecord,
) (string, time.Time, error) {
	if err := ValidateUploadRecord(record); err != nil {
		return "", time.Time{}, err
	}

	if record.Status != UploadStatusConsumed {
		return "", time.Time{}, ErrInvalidUploadRecord
	}

	result, err := s.presigner.PresignGetObject(
		ctx,
		&s3.GetObjectInput{
			Bucket:                     aws.String(s.bucket),
			Key:                        aws.String(record.ObjectKey),
			VersionId:                  aws.String(record.VersionID),
			ResponseContentType:        aws.String(record.ContentType),
			ResponseContentDisposition: aws.String("inline"),
			ResponseCacheControl:       aws.String("no-store"),
		},
		func(opts *s3.PresignOptions) {
			opts.Expires = DownloadURLTTL
		},
	)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("presign KYC download: %w", err)
	}

	return result.URL, s.now().UTC().Add(DownloadURLTTL), nil
}
