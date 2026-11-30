package kycstorage

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

var ErrNotConfigured = errors.New("KYC storage not configured")

type PutObjectPresigner interface {
	PresignPutObject(
		ctx context.Context,
		input *s3.PutObjectInput,
		opts ...func(*s3.PresignOptions),
	) (*v4.PresignedHTTPRequest, error)
}

type S3Signer struct {
	presigner PutObjectPresigner
	bucket    string
	now       func() time.Time
}

func NewS3Signer(
	presigner PutObjectPresigner,
	bucket string,
) (*S3Signer, error) {
	bucket = strings.TrimSpace(bucket)

	if presigner == nil || bucket == "" {
		return nil, ErrNotConfigured
	}

	return &S3Signer{
		presigner: presigner,
		bucket:    bucket,
		now:       time.Now,
	}, nil
}

func (s *S3Signer) CreateUploadTicket(
	ctx context.Context,
	req UploadRequest,
) (*UploadTicket, error) {
	if err := ValidateUploadRequest(req); err != nil {
		return nil, err
	}

	extension, err := AllowedDocumentExtension(req.ContentType)
	if err != nil {
		return nil, err
	}

	objectKey, err := GenerateObjectKey(
		req.OwnerType,
		req.OwnerID,
		extension,
	)
	if err != nil {
		return nil, err
	}

	result, err := s.presigner.PresignPutObject(
		ctx,
		&s3.PutObjectInput{
			Bucket:        aws.String(s.bucket),
			Key:           aws.String(objectKey),
			ContentType:   aws.String(strings.ToLower(strings.TrimSpace(req.ContentType))),
			ContentLength: aws.Int64(req.SizeBytes),
		},
		func(opts *s3.PresignOptions) {
			opts.Expires = UploadURLTTL
		},
	)
	if err != nil {
		return nil, fmt.Errorf("presign KYC upload: %w", err)
	}

	return &UploadTicket{
		ObjectKey:   objectKey,
		UploadURL:   result.URL,
		ContentType: strings.ToLower(strings.TrimSpace(req.ContentType)),
		ExpiresAt:   s.now().UTC().Add(UploadURLTTL),
	}, nil
}
