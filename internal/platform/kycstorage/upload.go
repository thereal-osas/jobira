package kycstorage

import (
	"errors"
	"strings"
	"time"
)

var ErrInvalidDocument = errors.New("invalid KYC document")

const (
	MaxDocumentBytes = 10 * 1024 * 1024
	UploadURLTTL     = 5 * time.Minute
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

func AllowedDocumentExtension(contentType string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(contentType)) {
	case "application/pdf":
		return ".pdf", nil
	case "image/jpeg":
		return ".jpg", nil
	case "image/png":
		return ".png", nil
	default:
		return "", ErrInvalidDocument
	}
}

func ValidateUploadRequest(req UploadRequest) error {
	if req.OwnerID == 0 {
		return ErrInvalidDocument
	}

	if req.OwnerType != "users" && req.OwnerType != "companies" {
		return ErrInvalidDocument
	}

	if req.SizeBytes <= 0 || req.SizeBytes > MaxDocumentBytes {
		return ErrInvalidDocument
	}

	if _, err := AllowedDocumentExtension(req.ContentType); err != nil {
		return err
	}

	return nil
}
