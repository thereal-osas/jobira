package kycstorage

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

type GetObjectClient interface {
	GetObject(
		ctx context.Context,
		input *s3.GetObjectInput,
		opts ...func(*s3.Options),
	) (*s3.GetObjectOutput, error)
}

type S3HeaderReader struct {
	client GetObjectClient
	bucket string
}

func NewS3HeaderReader(
	client GetObjectClient,
	bucket string,
) (*S3HeaderReader, error) {
	if client == nil {
		return nil, ErrNotConfigured
	}

	inspector, err := NewS3Inspector(
		&headerReaderHeadAdapter{},
		bucket,
	)
	if err != nil {
		return nil, err
	}

	return &S3HeaderReader{
		client: client,
		bucket: inspector.bucket,
	}, nil
}

type headerReaderHeadAdapter struct{}

func (*headerReaderHeadAdapter) HeadObject(
	ctx context.Context,
	input *s3.HeadObjectInput,
	opts ...func(*s3.Options),
) (*s3.HeadObjectOutput, error) {
	return nil, ErrNotConfigured
}

func (r *S3HeaderReader) ValidateDocumentHeader(
	ctx context.Context,
	req UploadRequest,
	objectKey string,
) error {
	if err := ValidateUploadRequest(req); err != nil {
		return err
	}

	if err := ValidateObjectKey(
		req.OwnerType,
		req.OwnerID,
		objectKey,
	); err != nil {
		return err
	}

	result, err := r.client.GetObject(
		ctx,
		&s3.GetObjectInput{
			Bucket: aws.String(r.bucket),
			Key:    aws.String(objectKey),
			Range:  aws.String("bytes=0-7"),
		},
	)
	if err != nil {
		return fmt.Errorf(
			"%w: read document header: %v",
			ErrDocumentNotVerified,
			err,
		)
	}

	if result == nil || result.Body == nil {
		return ErrDocumentNotVerified
	}
	defer result.Body.Close()

	header, err := io.ReadAll(
		io.LimitReader(result.Body, 9),
	)
	if err != nil {
		return fmt.Errorf(
			"%w: read document bytes: %v",
			ErrDocumentNotVerified,
			err,
		)
	}

	if len(header) > 8 {
		return ErrDocumentNotVerified
	}

	return ValidateFileSignature(
		req.ContentType,
		header,
	)
}

func (r *S3HeaderReader) ValidateDocumentVersionHeader(
	ctx context.Context,
	req UploadRequest,
	objectKey string,
	versionID string,
) error {
	if err := ValidateUploadRequest(req); err != nil {
		return err
	}

	if err := ValidateObjectKey(
		req.OwnerType,
		req.OwnerID,
		objectKey,
	); err != nil {
		return err
	}

	versionID = strings.TrimSpace(versionID)
	if versionID == "" || versionID == "null" {
		return ErrDocumentNotVerified
	}

	result, err := r.client.GetObject(
		ctx,
		&s3.GetObjectInput{
			Bucket:    aws.String(r.bucket),
			Key:       aws.String(objectKey),
			VersionId: aws.String(versionID),
			Range:     aws.String("bytes=0-7"),
		},
	)
	if err != nil {
		return fmt.Errorf(
			"%w: read versioned document header: %v",
			ErrDocumentNotVerified,
			err,
		)
	}

	if result == nil || result.Body == nil {
		return ErrDocumentNotVerified
	}
	defer result.Body.Close()

	header, err := io.ReadAll(io.LimitReader(result.Body, 9))
	if err != nil || len(header) > 8 {
		return ErrDocumentNotVerified
	}

	if err := ValidateFileSignature(req.ContentType, header); err != nil {
		return err
	}

	return nil
}
