package mediaupload

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"path"
	"strconv"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

var ErrPromotionFailed = errors.New("media promotion failed")

type ObjectPromoter interface {
	CopyObject(
		ctx context.Context,
		input *s3.CopyObjectInput,
		opts ...func(*s3.Options),
	) (*s3.CopyObjectOutput, error)

	DeleteObject(
		ctx context.Context,
		input *s3.DeleteObjectInput,
		opts ...func(*s3.Options),
	) (*s3.DeleteObjectOutput, error)
}

type S3Promoter struct {
	client ObjectPromoter
	bucket string
}

func NewS3Promoter(client ObjectPromoter, bucket string) (*S3Promoter, error) {
	if client == nil || strings.TrimSpace(bucket) == "" {
		return nil, ErrNotConfigured
	}

	return &S3Promoter{
		client: client,
		bucket: strings.TrimSpace(bucket),
	}, nil
}

func (p *S3Promoter) Promote(ctx context.Context, ownerType string, ownerID uint, pendingKey string) (string, error) {
	if !validPendingKey(ownerType, ownerID, pendingKey) {
		return "", ErrInvalidUpload
	}

	randomBytes := make([]byte, 16)
	if _, err := rand.Read(randomBytes); err != nil {
		return "", fmt.Errorf("%w: generate object key: %v", ErrPromotionFailed, err)
	}

	extension := path.Ext(pendingKey)

	finalKey := path.Join(
		"media",
		ownerType,
		strconv.FormatUint(uint64(ownerID), 10),
		hex.EncodeToString(randomBytes)+extension,
	)

	copySource := p.bucket + "/" + strings.ReplaceAll(
		url.PathEscape(pendingKey),
		"%2F",
		"/",
	)

	_, err := p.client.CopyObject(ctx, &s3.CopyObjectInput{
		Bucket:     aws.String(p.bucket),
		Key:        aws.String(finalKey),
		CopySource: aws.String(copySource),
	})

	if err != nil {
		return "", fmt.Errorf("%w: copy object: %v", ErrPromotionFailed, err)
	}

	return finalKey, nil
}

func (p *S3Promoter) PromoteVersion(ctx context.Context, ownerType string, ownerID uint, pendingKey string, versionID string) (string, error) {
	if !validPendingKey(ownerType, ownerID, pendingKey) {
		return "", ErrInvalidUpload
	}

	if versionID == "" || versionID == "null" {
		return "", ErrVersionRequired
	}

	randomBytes := make([]byte, 16)
	if _, err := rand.Read(randomBytes); err != nil {
		return "", fmt.Errorf("generate media key: %w", err)
	}

	finalKey := path.Join(
		"media",
		ownerType,
		strconv.FormatUint(uint64(ownerID), 10),
		hex.EncodeToString(randomBytes)+path.Ext(pendingKey),
	)

	copySource := p.bucket + "/" + strings.ReplaceAll(
		url.PathEscape(pendingKey),
		"%2F",
		"/",
	)
	copySource += "?versionId=" + url.QueryEscape(versionID)

	_, err := p.client.CopyObject(ctx, &s3.CopyObjectInput{
		Bucket:     aws.String(p.bucket),
		Key:        aws.String(finalKey),
		CopySource: aws.String(copySource),
	})

	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrPromotionFailed, err)
	}

	return finalKey, nil
}

func (p *S3Promoter) DeletePending(ctx context.Context, pendingKey string) error {
	if !strings.HasPrefix(pendingKey, "pending/") {
		return ErrInvalidUpload
	}

	_, err := p.client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(p.bucket),
		Key:    aws.String(pendingKey),
	})
	if err != nil {
		return fmt.Errorf("delete pending object: %w", err)
	}

	return nil
}

func (p *S3Promoter) DeleteFinal(ctx context.Context, finalKey string) error {
	if !strings.HasPrefix(finalKey, "media/") {
		return ErrInvalidUpload
	}

	_, err := p.client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(p.bucket),
		Key:    aws.String(finalKey),
	})
	if err != nil {
		return fmt.Errorf("delete final object: %w", err)
	}

	return nil
}
