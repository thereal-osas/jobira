package verifications

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/rodrigueghenda/jobira/internal/platform/kycstorage"
)

type mockVerifiedUploadLookup struct {
	record      *kycstorage.UploadRecord
	err         error
	called      bool
	uploadID    uint
	ownerType   string
	ownerID     uint
	requestedBy uint
}

func (m *mockVerifiedUploadLookup) GetVerifiedUpload(
	ctx context.Context,
	uploadID uint,
	ownerType string,
	ownerID uint,
	requestedBy uint,
) (*kycstorage.UploadRecord, error) {
	m.called = true
	m.uploadID = uploadID
	m.ownerType = ownerType
	m.ownerID = ownerID
	m.requestedBy = requestedBy
	return m.record, m.err
}

func TestService_CreateFromUploadID(t *testing.T) {
	repo := &mockSecureVerificationRepository{
		MockRepository: &MockRepository{},
	}
	lookup := &mockVerifiedUploadLookup{
		record: &kycstorage.UploadRecord{
			ID:          55,
			OwnerType:   "users",
			OwnerID:     12,
			RequestedBy: 12,
			ObjectKey:   "kyc/users/12/document.pdf",
			VersionID:   "version-1",
			Status:      kycstorage.UploadStatusVerified,
			ExpiresAt:   time.Now().Add(time.Hour),
		},
	}

	service := NewService(repo)
	service.SetVerifiedUploadLookup(lookup)

	request, err := service.CreateFromUploadID(
		context.Background(),
		12,
		VerificationTypeDBS,
		55,
	)
	if err != nil {
		t.Fatalf("secure cleaner submission failed: %v", err)
	}

	if !lookup.called ||
		lookup.uploadID != 55 ||
		lookup.ownerType != "users" ||
		lookup.ownerID != 12 ||
		lookup.requestedBy != 12 {
		t.Fatal("upload lookup did not use authenticated ownership")
	}

	if !repo.secureCalled {
		t.Fatal("secure transaction was not called")
	}

	if repo.lastUpload.ObjectKey != lookup.record.ObjectKey ||
		repo.lastUpload.VersionID != lookup.record.VersionID {
		t.Fatal("trusted upload metadata was not forwarded")
	}

	if request.DocumentURL != "" {
		t.Fatal("private document URL must not be returned")
	}

	if repo.MockRepository.createdRequest != nil {
		t.Fatal("legacy Create was called")
	}
}

func TestService_CreateCompanyFromUploadID(t *testing.T) {
	t.Run("Authorized", func(t *testing.T) {
		repo := &mockSecureVerificationRepository{
			MockRepository: &MockRepository{},
		}
		lookup := &mockVerifiedUploadLookup{
			record: &kycstorage.UploadRecord{
				ID:          77,
				OwnerType:   "companies",
				OwnerID:     20,
				RequestedBy: 12,
				ObjectKey:   "kyc/companies/20/document.pdf",
				VersionID:   "version-2",
				Status:      kycstorage.UploadStatusVerified,
				ExpiresAt:   time.Now().Add(time.Hour),
			},
		}
		authorizer := &MockCompanyVerificationAuthorizer{
			allowed: true,
		}

		service := NewService(repo)
		service.SetVerifiedUploadLookup(lookup)
		service.SetCompanyVerificationAuthorizer(authorizer)

		request, err := service.CreateCompanyFromUploadID(
			context.Background(),
			20,
			12,
			VerificationTypeInsurance,
			77,
		)
		if err != nil {
			t.Fatalf("secure company submission failed: %v", err)
		}

		if !authorizer.called ||
			!lookup.called ||
			lookup.ownerType != "companies" ||
			lookup.ownerID != 20 ||
			lookup.requestedBy != 12 ||
			!repo.secureCalled {
			t.Fatal("company authorisation or secure upload lookup failed")
		}

		if request.CompanyID == nil || *request.CompanyID != 20 {
			t.Fatal("incorrect company verification request")
		}
		if request.DocumentURL != "" {
			t.Fatal("private document URL must not be returned")
		}
	})

	t.Run("Unauthorized", func(t *testing.T) {
		repo := &mockSecureVerificationRepository{
			MockRepository: &MockRepository{},
		}
		lookup := &mockVerifiedUploadLookup{}
		authorizer := &MockCompanyVerificationAuthorizer{
			allowed: false,
		}

		service := NewService(repo)
		service.SetVerifiedUploadLookup(lookup)
		service.SetCompanyVerificationAuthorizer(authorizer)

		request, err := service.CreateCompanyFromUploadID(
			context.Background(),
			20,
			99,
			VerificationTypeInsurance,
			77,
		)

		if !errors.Is(err, ErrForbidden) {
			t.Fatalf("expected ErrForbidden, got %v", err)
		}
		if request != nil {
			t.Fatal("unauthorised request must be nil")
		}
		if lookup.called || repo.secureCalled {
			t.Fatal("unauthorised user reached upload lookup or transaction")
		}
	})
}
