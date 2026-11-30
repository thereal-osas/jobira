package verifications

import (
	"context"
	"errors"
	"testing"
)

type mockSecureVerificationRepository struct {
	*MockRepository
	secureCalled bool
	lastRequest  *VerificationRequest
	lastUpload   VerifiedUploadReference
	secureErr    error
}

func (m *mockSecureVerificationRepository) CreateWithVerifiedUpload(
	ctx context.Context,
	request *VerificationRequest,
	upload VerifiedUploadReference,
) error {
	m.secureCalled = true
	m.lastRequest = request
	m.lastUpload = upload
	if m.secureErr != nil {
		return m.secureErr
	}

	request.ID = 101
	request.DocumentURL = ""
	return nil
}

func TestService_SecureCleanerSubmission(t *testing.T) {
	repo := &mockSecureVerificationRepository{
		MockRepository: &MockRepository{},
	}
	service := NewService(repo)

	upload := VerifiedUploadReference{
		UploadID:  55,
		OwnerType: "users",
		OwnerID:   12,
		ObjectKey: "kyc/users/12/document.pdf",
		VersionID: "version-1",
	}

	request, err := service.CreateWithVerifiedUpload(
		context.Background(),
		12,
		VerificationTypeDBS,
		upload,
	)
	if err != nil {
		t.Fatalf("secure cleaner submission failed: %v", err)
	}
	if !repo.secureCalled {
		t.Fatal("secure repository transaction was not called")
	}
	if repo.MockRepository.createdRequest != nil {
		t.Fatal("legacy repository Create must not be called")
	}
	if request.ID != 101 ||
		request.UserID != 12 ||
		request.Status != StatusPending {
		t.Fatalf("unexpected verification request: %+v", request)
	}
	if request.DocumentURL != "" {
		t.Fatal("private document URL must not be exposed")
	}
	if repo.lastUpload.UploadID != upload.UploadID {
		t.Fatal("incorrect upload passed to repository")
	}
}

func TestService_SecureCompanySubmission(t *testing.T) {
	t.Run("Authorized", func(t *testing.T) {
		repo := &mockSecureVerificationRepository{
			MockRepository: &MockRepository{},
		}
		authorizer := &MockCompanyVerificationAuthorizer{
			allowed: true,
		}

		service := NewService(repo)
		service.SetCompanyVerificationAuthorizer(authorizer)

		upload := VerifiedUploadReference{
			UploadID:  77,
			OwnerType: "companies",
			OwnerID:   20,
			ObjectKey: "kyc/companies/20/document.pdf",
			VersionID: "version-2",
		}

		request, err := service.CreateCompanyWithVerifiedUpload(
			context.Background(),
			20,
			12,
			VerificationTypeInsurance,
			upload,
		)
		if err != nil {
			t.Fatalf("secure company submission failed: %v", err)
		}
		if !authorizer.called ||
			authorizer.lastCompanyID != 20 ||
			authorizer.lastUserID != 12 {
			t.Fatal("company authorisation was not checked correctly")
		}
		if !repo.secureCalled {
			t.Fatal("secure repository transaction was not called")
		}
		if repo.MockRepository.createdRequest != nil {
			t.Fatal("legacy repository Create must not be called")
		}
		if request.CompanyID == nil || *request.CompanyID != 20 ||
			request.SubmittedBy == nil || *request.SubmittedBy != 12 ||
			request.Status != StatusPending ||
			request.DocumentURL != "" {
			t.Fatalf("unexpected company verification request: %+v", request)
		}
	})

	t.Run("Forbidden", func(t *testing.T) {
		repo := &mockSecureVerificationRepository{
			MockRepository: &MockRepository{},
		}
		authorizer := &MockCompanyVerificationAuthorizer{
			allowed: false,
		}

		service := NewService(repo)
		service.SetCompanyVerificationAuthorizer(authorizer)

		upload := VerifiedUploadReference{
			UploadID:  77,
			OwnerType: "companies",
			OwnerID:   20,
			ObjectKey: "kyc/companies/20/document.pdf",
			VersionID: "version-2",
		}

		request, err := service.CreateCompanyWithVerifiedUpload(
			context.Background(),
			20,
			99,
			VerificationTypeInsurance,
			upload,
		)
		if !errors.Is(err, ErrForbidden) {
			t.Fatalf("expected ErrForbidden, got %v", err)
		}
		if request != nil {
			t.Fatal("unauthorised submission returned a request")
		}
		if !authorizer.called {
			t.Fatal("company authorisation was not checked")
		}
		if repo.secureCalled || repo.MockRepository.createdRequest != nil {
			t.Fatal("unauthorised user reached the repository")
		}
	})
}
