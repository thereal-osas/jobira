package verifications

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/rodrigueghenda/jobira/internal/platform/kycstorage"
)

type invalidKYCTicketIssuer struct {
	contentType string
	expiresAt   time.Time
}

func (m *invalidKYCTicketIssuer) CreateUploadTicket(
	ctx context.Context,
	req kycstorage.UploadRequest,
) (*kycstorage.UploadTicket, error) {
	extension, err := kycstorage.AllowedDocumentExtension(req.ContentType)
	if err != nil {
		return nil, err
	}

	key, err := kycstorage.GenerateObjectKey(
		req.OwnerType,
		req.OwnerID,
		extension,
	)
	if err != nil {
		return nil, err
	}

	return &kycstorage.UploadTicket{
		ObjectKey:   key,
		UploadURL:   "https://private-upload.example/test",
		ContentType: m.contentType,
		ExpiresAt:   m.expiresAt,
	}, nil
}

func TestKYCUploadTicket_RejectContentTypeMismatch(t *testing.T) {
	repo := &mockKYCPendingRepo{}

	issuer := &invalidKYCTicketIssuer{
		contentType: "image/png",
		expiresAt:   time.Now().Add(4 * time.Minute),
	}

	service := NewKYCUploadTicketService(issuer, repo, nil)

	result, err := service.CreateMine(
		context.Background(),
		12,
		"application/pdf",
		2048,
	)

	if !errors.Is(err, kycstorage.ErrInvalidDocument) {
		t.Fatalf("expected invalid document, got %v", err)
	}

	if result != nil || repo.called {
		t.Fatal("invalid ticket must not create a pending upload")
	}
}

func TestKYCUploadTicket_RejectExcessiveExpiry(t *testing.T) {
	repo := &mockKYCPendingRepo{}

	issuer := &invalidKYCTicketIssuer{
		contentType: "application/pdf",
		expiresAt:   time.Now().Add(30 * time.Minute),
	}

	service := NewKYCUploadTicketService(issuer, repo, nil)

	result, err := service.CreateMine(
		context.Background(),
		12,
		"application/pdf",
		2048,
	)

	if !errors.Is(err, kycstorage.ErrInvalidDocument) {
		t.Fatalf("expected invalid document, got %v", err)
	}

	if result != nil || repo.called {
		t.Fatal("excessive expiry must not create a pending upload")
	}
}
