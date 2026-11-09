package mediaupload

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

var (
	ErrInvalidUpload = errors.New("invalid media upload")
	ErrNotConfigured = errors.New("media upload storage not configured")
)

const (
	MaxImageBytes = 5 * 1024 * 1024
	UploadURLTTL  = 5 * time.Minute
)

type UploadRequest struct {
	OwnerType   string
	OwnerID     uint
	ContentType string
	SizeBytes   int64
}

type UploadTicket struct {
	ObjectKey   string    `json:"object_key"`
	UploadURL   string    `json:"upload_url"`
	ContentType string    `json:"content_type"`
	ExpiresAt   time.Time `json:"expires_at"`
}

type PutObjectPresigner interface {
	PresignPutObject(ctx context.Context, input *s3.PutObjectInput, opts ...func(*s3.PresignOptions),
	) (*v4.PresignedHTTPRequest, error)
}

type GetObjectPresigner interface {
	PresignGetObject(ctx context.Context, input *s3.GetObjectInput, opts ...func(*s3.PresignOptions),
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
	if presigner == nil || strings.TrimSpace(bucket) == "" {
		return nil, ErrNotConfigured
	}

	return &S3Signer{
		presigner: presigner,
		bucket:    strings.TrimSpace(bucket),
		now:       time.Now,
	}, nil
}

const DownloadURLTTL = 5 * time.Minute

type S3DownloadSigner struct {
	presigner GetObjectPresigner
	bucket    string
}

func NewS3DownloadSigner(
	presigner GetObjectPresigner,
	bucket string,
) (*S3DownloadSigner, error) {
	if presigner == nil || strings.TrimSpace(bucket) == "" {
		return nil, ErrNotConfigured
	}

	return &S3DownloadSigner{
		presigner: presigner,
		bucket:    strings.TrimSpace(bucket),
	}, nil
}

func (s *S3DownloadSigner) CreateDownloadURL(
	ctx context.Context,
	objectKey string,
) (string, error) {
	objectKey = strings.TrimSpace(objectKey)

	if !strings.HasPrefix(objectKey, "media/") ||
		strings.Contains(objectKey, "..") ||
		strings.Contains(objectKey, "\\") {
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
		return "", fmt.Errorf("presign media download: %w", err)
	}

	return result.URL, nil
}

func (s *S3Signer) CreateUploadTicket(ctx context.Context, req UploadRequest) (*UploadTicket, error) {
	if req.OwnerID == 0 || (req.OwnerType != "users" && req.OwnerType != "companies") ||
		req.SizeBytes <= 0 ||
		req.SizeBytes > MaxImageBytes {
		return nil, ErrInvalidUpload
	}

	extension, ok := allowedImageExtension(req.ContentType)
	if !ok {
		return nil, ErrInvalidUpload
	}

	randomBytes := make([]byte, 16)
	if _, err := rand.Read(randomBytes); err != nil {
		return nil, fmt.Errorf("generate media key: %w", err)
	}

	key := path.Join(
		"pending",
		req.OwnerType,
		fmt.Sprint(req.OwnerID),
		hex.EncodeToString(randomBytes)+extension,
	)

	expiresAt := s.now().UTC().Add(UploadURLTTL)

	result, err := s.presigner.PresignPutObject(
		ctx,
		&s3.PutObjectInput{
			Bucket:      aws.String(s.bucket),
			Key:         aws.String(key),
			ContentType: aws.String(req.ContentType),
		},
		func(opts *s3.PresignOptions) {
			opts.Expires = UploadURLTTL
		},
	)
	if err != nil {
		return nil, fmt.Errorf("presign media upload: %w", err)
	}

	return &UploadTicket{
		ObjectKey:   key,
		UploadURL:   result.URL,
		ContentType: req.ContentType,
		ExpiresAt:   expiresAt,
	}, nil
}

func allowedImageExtension(contentType string) (string, bool) {
	switch contentType {
	case "image/jpeg":
		return ".jpg", true
	case "image/png":
		return ".png", true
	case "image/webp":
		return ".webp", true
	default:
		return "", false
	}
}
