package kycstorage

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

var ErrDocumentNotVerified = errors.New("KYC document not verified")

type HeadObjectClient interface {
	HeadObject(
		ctx context.Context,
		input *s3.HeadObjectInput,
		opts ...func(*s3.Options),
	) (*s3.HeadObjectOutput, error)
}

type VerifiedObject struct {
	ObjectKey string
	VersionID string
}

type S3Inspector struct {
	client HeadObjectClient
	bucket string
}

func NewS3Inspector(
	client HeadObjectClient,
	bucket string,
) (*S3Inspector, error) {
	bucket = strings.TrimSpace(bucket)

	if client == nil || bucket == "" {
		return nil, ErrNotConfigured
	}

	return &S3Inspector{
		client: client,
		bucket: bucket,
	}, nil
}

func (s *S3Inspector) VerifyDocument(
	ctx context.Context,
	req UploadRequest,
	objectKey string,
) error {
	_, err := s.InspectDocument(ctx, req, objectKey)
	return err
}

func (s *S3Inspector) InspectDocument(
	ctx context.Context,
	req UploadRequest,
	objectKey string,
) (*VerifiedObject, error) {
	if err := ValidateUploadRequest(req); err != nil {
		return nil, err
	}

	if err := ValidateObjectKey(
		req.OwnerType,
		req.OwnerID,
		objectKey,
	); err != nil {
		return nil, err
	}

	result, err := s.client.HeadObject(
		ctx,
		&s3.HeadObjectInput{
			Bucket: aws.String(s.bucket),
			Key:    aws.String(objectKey),
		},
	)
	if err != nil {
		return nil, fmt.Errorf(
			"%w: inspect uploaded object: %v",
			ErrDocumentNotVerified,
			err,
		)
	}

	if result == nil || result.ContentLength == nil {
		return nil, ErrDocumentNotVerified
	}

	size := aws.ToInt64(result.ContentLength)

	if size <= 0 ||
		size > MaxDocumentBytes ||
		size != req.SizeBytes {
		return nil, ErrDocumentNotVerified
	}

	actualType := strings.ToLower(
		strings.TrimSpace(aws.ToString(result.ContentType)),
	)

	expectedType := strings.ToLower(
		strings.TrimSpace(req.ContentType),
	)

	if actualType != expectedType {
		return nil, ErrDocumentNotVerified
	}

	extension, err := AllowedDocumentExtension(expectedType)
	if err != nil {
		return nil, err
	}

	if !strings.HasSuffix(objectKey, extension) {
		return nil, ErrDocumentNotVerified
	}

	versionID := strings.TrimSpace(
		aws.ToString(result.VersionId),
	)

	if versionID == "" || versionID == "null" {
		return nil, ErrDocumentNotVerified
	}

	return &VerifiedObject{
		ObjectKey: objectKey,
		VersionID: versionID,
	}, nil
}
