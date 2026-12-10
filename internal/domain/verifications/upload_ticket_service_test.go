package verifications

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/rodrigueghenda/jobira/internal/platform/kycstorage"
)

type mockKYCTicketIssuer struct {
	called bool
	req    kycstorage.UploadRequest
}

func (m *mockKYCTicketIssuer) CreateUploadTicket(
	ctx context.Context,
	req kycstorage.UploadRequest,
) (*kycstorage.UploadTicket, error) {
	m.called = true
	m.req = req

	return &kycstorage.UploadTicket{
		ObjectKey:   mustGenerateKYCMockKey(req),
		UploadURL:   "https://private-upload.example/test",
		ContentType: req.ContentType,
		ExpiresAt:   time.Now().Add(5 * time.Minute),
	}, nil
}

type mockKYCPendingRepo struct {
	called bool
	record *kycstorage.UploadRecord
}

func (m *mockKYCPendingRepo) CreatePending(
	ctx context.Context,
	record *kycstorage.UploadRecord,
) error {
	m.called = true
	m.record = record
	record.ID = 101
	record.CreatedAt = time.Now()
	return nil
}

func TestKYCUploadTicket_Personal(t *testing.T) {
	issuer := &mockKYCTicketIssuer{}
	repo := &mockKYCPendingRepo{}

	service := NewKYCUploadTicketService(issuer, repo, nil)

	result, err := service.CreateMine(
		context.Background(),
		12,
		"application/pdf",
		2048,
	)

	if err != nil {
		t.Fatalf("personal upload ticket failed: %v", err)
	}
	if !issuer.called || !repo.called {
		t.Fatal("issuer and repository must both be called")
	}
	if issuer.req.OwnerType != "users" ||
		issuer.req.OwnerID != 12 ||
		repo.record.RequestedBy != 12 {
		t.Fatal("incorrect personal upload ownership")
	}
	if result.UploadID != 101 {
		t.Fatal("incorrect upload ID")
	}
}

func TestKYCUploadTicket_Company(t *testing.T) {
	t.Run("Authorized", func(t *testing.T) {
		issuer := &mockKYCTicketIssuer{}
		repo := &mockKYCPendingRepo{}
		authorizer := &MockCompanyVerificationAuthorizer{allowed: true}

		service := NewKYCUploadTicketService(
			issuer,
			repo,
			authorizer,
		)

		result, err := service.CreateForCompany(
			context.Background(),
			20,
			12,
			"application/pdf",
			4096,
		)

		if err != nil {
			t.Fatalf("company upload ticket failed: %v", err)
		}
		if result.UploadID != 101 ||
			repo.record.OwnerType != "companies" ||
			repo.record.OwnerID != 20 ||
			repo.record.RequestedBy != 12 {
			t.Fatal("incorrect company upload ownership")
		}
	})

	t.Run("Unauthorized", func(t *testing.T) {
		issuer := &mockKYCTicketIssuer{}
		repo := &mockKYCPendingRepo{}
		authorizer := &MockCompanyVerificationAuthorizer{allowed: false}

		service := NewKYCUploadTicketService(
			issuer,
			repo,
			authorizer,
		)

		result, err := service.CreateForCompany(
			context.Background(),
			20,
			99,
			"application/pdf",
			4096,
		)

		if !errors.Is(err, ErrForbidden) {
			t.Fatalf("expected forbidden, got %v", err)
		}
		if result != nil || issuer.called || repo.called {
			t.Fatal("unauthorised company upload was processed")
		}
	})
}

func mustGenerateKYCMockKey(req kycstorage.UploadRequest) string {
	extension, err := kycstorage.AllowedDocumentExtension(req.ContentType)
	if err != nil {
		panic(err)
	}

	key, err := kycstorage.GenerateObjectKey(
		req.OwnerType,
		req.OwnerID,
		extension,
	)
	if err != nil {
		panic(err)
	}

	return key
}
