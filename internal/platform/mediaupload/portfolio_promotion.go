package mediaupload

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/url"
	"path"
	"strconv"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

func (p *S3Promoter) PromotePortfolioVersion(
	ctx context.Context,
	ownerType string,
	ownerID uint,
	verified *VerifiedPortfolioObject,
) (string, error) {
	if verified == nil ||
		!validPortfolioPendingKey(
			ownerType, ownerID, verified.ObjectKey,
		) {
		return "", ErrInvalidUpload
	}

	if verified.VersionID == "" ||
		verified.VersionID == "null" {
		return "", ErrVersionRequired
	}

	digest, err := hex.DecodeString(
		verified.Metadata.ContentSHA256,
	)

	if err != nil ||
		len(digest) != 32 ||
		hex.EncodeToString(digest) !=
			verified.Metadata.ContentSHA256 {
		return "", ErrInvalidPortfolioMedia
	}

	extension := path.Ext(verified.ObjectKey)

	if extension == ".mp4" {
		if verified.Metadata.Format != "video" ||
			verified.Metadata.DurationSeconds < 1 ||
			verified.Metadata.DurationSeconds >
				MaxPortfolioVideoSeconds {
			return "", ErrInvalidPortfolioMedia
		}
	} else if verified.Metadata.Format != "photo" ||
		verified.Metadata.DurationSeconds != 0 {
		return "", ErrInvalidPortfolioMedia
	}

	randomBytes := make([]byte, 16)

	if _, err := rand.Read(randomBytes); err != nil {
		return "", err
	}

	finalKey := path.Join(
		"portfolio-media",
		ownerType,
		strconv.FormatUint(uint64(ownerID), 10),
		hex.EncodeToString(randomBytes)+extension,
	)

	copySource := p.bucket + "/" +
		strings.ReplaceAll(
			url.PathEscape(verified.ObjectKey),
			"%2F",
			"/",
		)

	copySource += "?versionId=" +
		url.QueryEscape(verified.VersionID)

	_, err = p.client.CopyObject(
		ctx,
		&s3.CopyObjectInput{
			Bucket:     aws.String(p.bucket),
			Key:        aws.String(finalKey),
			CopySource: aws.String(copySource),
		},
	)

	if err != nil {
		return "", fmt.Errorf(
			"%w: %v", ErrPromotionFailed, err,
		)
	}

	return finalKey, nil
}

func validPortfolioFinalKey(
	ownerType string,
	ownerID uint,
	key string,
) bool {
	if !strings.HasPrefix(key, "portfolio-media/") {
		return false
	}

	pendingEquivalent := "portfolio-pending/" +
		strings.TrimPrefix(key, "portfolio-media/")

	return validPortfolioPendingKey(
		ownerType, ownerID, pendingEquivalent,
	)
}

func (p *S3Promoter) DeletePortfolioFinal(
	ctx context.Context,
	ownerType string,
	ownerID uint,
	key string,
) error {
	if !validPortfolioFinalKey(
		ownerType, ownerID, key,
	) {
		return ErrInvalidUpload
	}

	_, err := p.client.DeleteObject(
		ctx,
		&s3.DeleteObjectInput{
			Bucket: aws.String(p.bucket),
			Key:    aws.String(key),
		},
	)

	return err
}

func (p *S3Promoter) DeletePortfolioPendingVersion(
	ctx context.Context,
	ownerType string,
	ownerID uint,
	verified *VerifiedPortfolioObject,
) error {
	if verified == nil ||
		!validPortfolioPendingKey(
			ownerType, ownerID, verified.ObjectKey,
		) {
		return ErrInvalidUpload
	}

	if verified.VersionID == "" ||
		verified.VersionID == "null" {
		return ErrVersionRequired
	}

	_, err := p.client.DeleteObject(
		ctx,
		&s3.DeleteObjectInput{
			Bucket:    aws.String(p.bucket),
			Key:       aws.String(verified.ObjectKey),
			VersionId: aws.String(verified.VersionID),
		},
	)

	return err
}
