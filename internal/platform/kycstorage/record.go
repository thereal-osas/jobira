package kycstorage

import (
	"errors"
	"strings"
	"time"
)

var ErrInvalidUploadRecord = errors.New("invalid KYC upload record")

const (
	UploadStatusPending  = "pending"
	UploadStatusVerified = "verified"
	UploadStatusConsumed = "consumed"
)

type UploadRecord struct {
	ID          uint
	OwnerType   string
	OwnerID     uint
	RequestedBy uint
	ObjectKey   string
	ContentType string
	SizeBytes   int64
	VersionID   string
	Status      string
	ExpiresAt   time.Time
	CreatedAt   time.Time
}

func ValidateUploadRecord(record UploadRecord) error {
	if record.ID == 0 || record.RequestedBy == 0 {
		return ErrInvalidUploadRecord
	}

	if err := ValidateUploadRequest(UploadRequest{
		OwnerType:   record.OwnerType,
		OwnerID:     record.OwnerID,
		ContentType: record.ContentType,
		SizeBytes:   record.SizeBytes,
	}); err != nil {
		return errors.Join(ErrInvalidUploadRecord, err)
	}

	if err := ValidateObjectKey(
		record.OwnerType,
		record.OwnerID,
		record.ObjectKey,
	); err != nil {
		return errors.Join(ErrInvalidUploadRecord, err)
	}

	extension, err := AllowedDocumentExtension(record.ContentType)
	if err != nil || !strings.HasSuffix(record.ObjectKey, extension) {
		return ErrInvalidUploadRecord
	}

	switch record.Status {
	case UploadStatusPending:
		if record.VersionID != "" {
			return ErrInvalidUploadRecord
		}

	case UploadStatusVerified, UploadStatusConsumed:
		versionID := strings.TrimSpace(record.VersionID)

		if versionID == "" || versionID == "null" {
			return ErrInvalidUploadRecord
		}

	default:
		return ErrInvalidUploadRecord
	}

	if record.ExpiresAt.IsZero() ||
		record.CreatedAt.IsZero() ||
		!record.ExpiresAt.After(record.CreatedAt) {
		return ErrInvalidUploadRecord
	}

	return nil
}
