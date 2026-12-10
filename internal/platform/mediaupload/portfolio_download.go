package mediaupload

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

func (s *S3DownloadSigner) CreatePortfolioDownloadURL(
	ctx context.Context,
	ownerType string,
	ownerID uint,
	objectKey string,
) (string, error) {
	if !validPortfolioFinalKey(
		ownerType, ownerID, objectKey,
	) {
		return "", ErrInvalidUpload
	}

	result, err := s.presigner.PresignGetObject(
		ctx,
		&s3.GetObjectInput{
			Bucket: aws.String(s.bucket),
			Key:    aws.String(objectKey),
		},
		func(opts *s3.PresignOptions) {
			opts.Expires = DownloadURLTTL
		},
	)

	if err != nil {
		return "", fmt.Errorf(
			"presign portfolio download: %w", err,
		)
	}

	if result == nil || result.URL == "" {
		return "", ErrInvalidUpload
	}

	return result.URL, nil
}
