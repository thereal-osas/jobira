package mediaupload

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

type VerifiedPortfolioObject struct {
	ObjectKey string
	VersionID string
	Metadata  PortfolioMetadata
}

func portfolioUploadFormat(
	contentType string,
) (string, int64, bool) {
	if contentType == "video/mp4" {
		return ".mp4", MaxPortfolioVideoBytes, true
	}

	extension, ok := allowedImageExtension(contentType)

	if !ok {
		return "", 0, false
	}

	return extension, MaxImageBytes, true
}

func portfolioContentType(
	extension string,
) string {
	if extension == ".mp4" {
		return "video/mp4"
	}

	return contentTypeForExtension(extension)
}

func validPortfolioPendingKey(
	ownerType string,
	ownerID uint,
	key string,
) bool {
	if ownerID == 0 ||
		(ownerType != "users" && ownerType != "companies") {
		return false
	}

	parts := strings.Split(key, "/")

	if len(parts) != 4 ||
		parts[0] != "portfolio-pending" ||
		parts[1] != ownerType ||
		parts[2] != strconv.FormatUint(uint64(ownerID), 10) {
		return false
	}

	extension := path.Ext(parts[3])

	if portfolioContentType(extension) == "" {
		return false
	}

	randomPart := strings.TrimSuffix(parts[3], extension)

	if len(randomPart) != 32 {
		return false
	}

	decoded, err := hex.DecodeString(randomPart)

	return err == nil &&
		len(decoded) == 16 &&
		hex.EncodeToString(decoded) == randomPart
}

func (s *S3Signer) CreatePortfolioUploadTicket(
	ctx context.Context,
	req UploadRequest,
) (*UploadTicket, error) {
	extension, limit, ok := portfolioUploadFormat(
		req.ContentType,
	)

	if !ok ||
		req.OwnerID == 0 ||
		(req.OwnerType != "users" &&
			req.OwnerType != "companies") ||
		req.SizeBytes <= 0 ||
		req.SizeBytes > limit {
		return nil, ErrInvalidUpload
	}

	randomBytes := make([]byte, 16)

	if _, err := rand.Read(randomBytes); err != nil {
		return nil, err
	}

	key := path.Join(
		"portfolio-pending",
		req.OwnerType,
		strconv.FormatUint(uint64(req.OwnerID), 10),
		hex.EncodeToString(randomBytes)+extension,
	)

	result, err := s.presigner.PresignPutObject(
		ctx,
		&s3.PutObjectInput{
			Bucket:        aws.String(s.bucket),
			Key:           aws.String(key),
			ContentType:   aws.String(req.ContentType),
			ContentLength: aws.Int64(req.SizeBytes),
		},
		func(opts *s3.PresignOptions) {
			opts.Expires = UploadURLTTL
		},
	)

	if err != nil {
		return nil, fmt.Errorf(
			"presign portfolio upload: %w", err,
		)
	}

	if result == nil || result.URL == "" {
		return nil, ErrInvalidUpload
	}

	return &UploadTicket{
		ObjectKey:   key,
		UploadURL:   result.URL,
		ContentType: req.ContentType,
		ExpiresAt:   s.now().UTC().Add(UploadURLTTL),
	}, nil
}

func (v *S3Verifier) VerifyPortfolioVersion(
	ctx context.Context,
	ownerType string,
	ownerID uint,
	objectKey string,
	inspector PortfolioVideoInspector,
) (*VerifiedPortfolioObject, error) {
	if !validPortfolioPendingKey(
		ownerType, ownerID, objectKey,
	) {
		return nil, ErrInvalidUpload
	}

	contentType := portfolioContentType(
		path.Ext(objectKey),
	)

	_, limit, ok := portfolioUploadFormat(contentType)

	if !ok {
		return nil, ErrInvalidPortfolioMedia
	}

	if contentType == "video/mp4" && inspector == nil {
		return nil, ErrVideoInspectionUnavailable
	}

	head, err := v.client.HeadObject(
		ctx,
		&s3.HeadObjectInput{
			Bucket: aws.String(v.bucket),
			Key:    aws.String(objectKey),
		},
	)

	if err != nil {
		return nil, err
	}

	if head == nil {
		return nil, ErrInvalidPortfolioMedia
	}

	versionID := aws.ToString(head.VersionId)

	if versionID == "" || versionID == "null" {
		return nil, ErrVersionRequired
	}

	pinned, err := v.client.HeadObject(
		ctx,
		&s3.HeadObjectInput{
			Bucket:    aws.String(v.bucket),
			Key:       aws.String(objectKey),
			VersionId: aws.String(versionID),
		},
	)

	if err != nil {
		return nil, err
	}

	if pinned == nil ||
		aws.ToString(pinned.VersionId) != versionID ||
		pinned.ContentLength == nil ||
		*pinned.ContentLength <= 0 ||
		*pinned.ContentLength > limit ||
		aws.ToString(pinned.ContentType) != contentType {
		return nil, ErrInvalidPortfolioMedia
	}

	object, err := v.client.GetObject(
		ctx,
		&s3.GetObjectInput{
			Bucket:    aws.String(v.bucket),
			Key:       aws.String(objectKey),
			VersionId: aws.String(versionID),
		},
	)

	if err != nil {
		return nil, err
	}

	if object == nil || object.Body == nil {
		return nil, ErrInvalidPortfolioMedia
	}

	defer object.Body.Close()

	if aws.ToString(object.VersionId) != versionID {
		return nil, ErrInvalidPortfolioMedia
	}

	data, err := io.ReadAll(
		io.LimitReader(object.Body, limit+1),
	)

	if err != nil {
		return nil, err
	}

	if int64(len(data)) != *pinned.ContentLength ||
		int64(len(data)) > limit {
		return nil, ErrInvalidPortfolioMedia
	}

	metadata, err := InspectPortfolioMetadata(
		ctx,
		data,
		contentType,
		inspector,
	)

	if err != nil {
		return nil, err
	}

	return &VerifiedPortfolioObject{
		ObjectKey: objectKey,
		VersionID: versionID,
		Metadata:  metadata,
	}, nil
}
