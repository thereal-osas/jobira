package mediaupload

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"path"
	"strconv"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

var ErrInvalidImage = errors.New("invalid uploaded image")
var ErrVersionRequired = errors.New("S3 object verisioning is required")

type ObjectReader interface {
	HeadObject(
		ctx context.Context,
		input *s3.HeadObjectInput,
		opts ...func(*s3.Options),
	) (*s3.HeadObjectOutput, error)

	GetObject(
		ctx context.Context,
		input *s3.GetObjectInput,
		opts ...func(*s3.Options),
	) (*s3.GetObjectOutput, error)
}

type S3Verifier struct {
	client ObjectReader
	bucket string
}

func NewS3Verifier(client ObjectReader, bucket string) (*S3Verifier, error) {
	if client == nil || strings.TrimSpace(bucket) == "" {
		return nil, ErrNotConfigured
	}

	return &S3Verifier{
		client: client,
		bucket: strings.TrimSpace(bucket),
	}, nil
}

func (v *S3Verifier) Verify(ctx context.Context, ownerType string, ownerID uint, objectKey string) error {
	if !validPendingKey(ownerType, ownerID, objectKey) {
		return ErrInvalidUpload
	}

	head, err := v.client.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: aws.String(v.bucket),
		Key:    aws.String(objectKey),
	})
	if err != nil {
		return fmt.Errorf("inspect uploaded object: %w", err)
	}

	if head.ContentLength == nil ||
		*head.ContentLength <= 0 ||
		*head.ContentLength > MaxImageBytes {
		return ErrInvalidImage
	}

	expectedType := contentTypeForExtension(path.Ext(objectKey))
	if expectedType == "" || aws.ToString(head.ContentType) != expectedType {
		return ErrInvalidImage
	}

	object, err := v.client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(v.bucket),
		Key:    aws.String(objectKey),
	})
	if err != nil {
		return fmt.Errorf("read uploaded object: %w", err)
	}
	defer object.Body.Close()

	data, err := io.ReadAll(io.LimitReader(object.Body, MaxImageBytes+1))
	if err != nil {
		return fmt.Errorf("read image contents: %w", err)
	}

	if len(data) == 0 ||
		len(data) > MaxImageBytes ||
		int64(len(data)) != *head.ContentLength {
		return ErrInvalidImage
	}

	if !validImageContents(data, expectedType) {
		return ErrInvalidImage
	}

	return nil
}

type VerifiedObject struct {
	ObjectKey string
	VersionID string
}

func (v *S3Verifier) VerifyVersion(
	ctx context.Context,
	ownerType string,
	ownerID uint,
	objectKey string,
) (*VerifiedObject, error) {
	if !validPendingKey(ownerType, ownerID, objectKey) {
		return nil, ErrInvalidUpload
	}

	// Identify the current object version.
	head, err := v.client.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: aws.String(v.bucket),
		Key:    aws.String(objectKey),
	})
	if err != nil {
		return nil, fmt.Errorf("inspect uploaded object: %w", err)
	}

	versionID := aws.ToString(head.VersionId)
	if versionID == "" || versionID == "null" {
		return nil, ErrVersionRequired
	}

	// Pin metadata to the exact version selected above.
	versionedHead, err := v.client.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket:    aws.String(v.bucket),
		Key:       aws.String(objectKey),
		VersionId: aws.String(versionID),
	})
	if err != nil {
		return nil, fmt.Errorf("inspect uploaded version: %w", err)
	}

	if versionedHead.ContentLength == nil ||
		*versionedHead.ContentLength <= 0 ||
		*versionedHead.ContentLength > MaxImageBytes {
		return nil, ErrInvalidImage
	}

	expectedType := contentTypeForExtension(path.Ext(objectKey))
	if expectedType == "" ||
		aws.ToString(versionedHead.ContentType) != expectedType {
		return nil, ErrInvalidImage
	}

	// Read bytes from that same immutable version.
	object, err := v.client.GetObject(ctx, &s3.GetObjectInput{
		Bucket:    aws.String(v.bucket),
		Key:       aws.String(objectKey),
		VersionId: aws.String(versionID),
	})
	if err != nil {
		return nil, fmt.Errorf("read uploaded version: %w", err)
	}
	if object == nil || object.Body == nil {
		return nil, ErrInvalidImage
	}
	defer object.Body.Close()

	// Reject an unexpected version returned by S3.
	if returnedVersion := aws.ToString(object.VersionId); returnedVersion != "" &&
		returnedVersion != versionID {
		return nil, ErrInvalidImage
	}

	data, err := io.ReadAll(io.LimitReader(object.Body, MaxImageBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read image contents: %w", err)
	}

	if len(data) == 0 ||
		len(data) > MaxImageBytes ||
		int64(len(data)) != *versionedHead.ContentLength {
		return nil, ErrInvalidImage
	}

	if !validImageContents(data, expectedType) {
		return nil, ErrInvalidImage
	}

	return &VerifiedObject{
		ObjectKey: objectKey,
		VersionID: versionID,
	}, nil
}

func validPendingKey(ownerType string, ownerID uint, key string) bool {
	if ownerID == 0 {
		return false
	}

	if ownerType != "users" && ownerType != "companies" {
		return false
	}

	parts := strings.Split(key, "/")
	if len(parts) != 4 {
		return false
	}

	if parts[0] != "pending" ||
		parts[1] != ownerType ||
		parts[2] != strconv.FormatUint(uint64(ownerID), 10) {
		return false
	}

	filename := parts[3]
	extension := path.Ext(filename)
	if contentTypeForExtension(extension) == "" {
		return false
	}

	randomPart := strings.TrimSuffix(filename, extension)
	if len(randomPart) != 32 {
		return false
	}

	decoded, err := hex.DecodeString(randomPart)
	if err != nil || len(decoded) != 16 {
		return false
	}

	return hex.EncodeToString(decoded) == randomPart
}

func contentTypeForExtension(extension string) string {
	switch extension {
	case ".jpg":
		return "image/jpeg"
	case ".png":
		return "image/png"
	case ".webp":
		return "image/webp"
	default:
		return ""

	}
}

func validImageContents(data []byte, expectedType string) bool {
	if expectedType == "image/webp" {
		return len(data) >= 12 &&
			bytes.Equal(data[:4], []byte("RIFF")) &&
			bytes.Equal(data[8:12], []byte("WEBP"))
	}

	_, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return false
	}

	if expectedType == "image/jpeg" {
		return format == "jpeg"
	}

	if expectedType == "image/png" {
		return format == "png"
	}

	return false
}
