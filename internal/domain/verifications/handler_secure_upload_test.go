package verifications

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/rodrigueghenda/jobira/internal/platform/kycstorage"
)

func newSecureVerificationTestRouter(
	repo *mockSecureVerificationRepository,
	lookup *mockVerifiedUploadLookup,
	authorizer *MockCompanyVerificationAuthorizer,
	userID uint,
) *chi.Mux {
	service := NewService(repo)
	service.SetVerifiedUploadLookup(lookup)
	service.SetCompanyVerificationAuthorizer(authorizer)

	router := chi.NewRouter()
	RegisterRoutes(
		router,
		NewHandler(service),
		verificationsTestAuth(userID, "cleaner"),
		verificationsPassthroughAdmin,
	)
	return router
}

func TestHandler_SecureCleanerHTTP(t *testing.T) {
	t.Run("VerifiedUpload", func(t *testing.T) {
		repo := &mockSecureVerificationRepository{
			MockRepository: &MockRepository{},
		}
		lookup := &mockVerifiedUploadLookup{
			record: &kycstorage.UploadRecord{
				ID: 55, OwnerType: "users",
				OwnerID: 12, RequestedBy: 12,
				ObjectKey: "kyc/users/12/document.pdf",
				VersionID: "version-1",
				Status:    kycstorage.UploadStatusVerified,
			},
		}

		router := newSecureVerificationTestRouter(repo, lookup, nil, 12)
		req := httptest.NewRequest(
			http.MethodPost,
			"/verifications/",
			bytes.NewBufferString(`{"verification_type":"dbs_check","upload_id":55}`),
		)
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)

		if res.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d: %s", res.Code, res.Body.String())
		}
		if !lookup.called || !repo.secureCalled {
			t.Fatal("secure lookup and transaction must be called")
		}
		if repo.MockRepository.createdRequest != nil {
			t.Fatal("legacy repository Create must not be called")
		}
	})

	t.Run("RejectLegacyURL", func(t *testing.T) {
		repo := &mockSecureVerificationRepository{
			MockRepository: &MockRepository{},
		}
		lookup := &mockVerifiedUploadLookup{}
		router := newSecureVerificationTestRouter(repo, lookup, nil, 12)

		req := httptest.NewRequest(
			http.MethodPost,
			"/verifications/",
			bytes.NewBufferString(`{"verification_type":"dbs_check","document_url":"https://example.com/document.pdf"}`),
		)
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)

		if res.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d: %s", res.Code, res.Body.String())
		}
		if lookup.called || repo.secureCalled {
			t.Fatal("legacy URL must not reach secure processing")
		}
	})
}

func TestHandler_SecureCompanyHTTP(t *testing.T) {
	t.Run("Authorized", func(t *testing.T) {
		repo := &mockSecureVerificationRepository{
			MockRepository: &MockRepository{},
		}
		lookup := &mockVerifiedUploadLookup{
			record: &kycstorage.UploadRecord{
				ID: 77, OwnerType: "companies",
				OwnerID: 20, RequestedBy: 12,
				ObjectKey: "kyc/companies/20/document.pdf",
				VersionID: "version-2",
				Status:    kycstorage.UploadStatusVerified,
			},
		}
		authorizer := &MockCompanyVerificationAuthorizer{allowed: true}
		router := newSecureVerificationTestRouter(repo, lookup, authorizer, 12)

		req := httptest.NewRequest(
			http.MethodPost,
			"/companies/20/verifications/",
			bytes.NewBufferString(`{"verification_type":"insurance","upload_id":77}`),
		)
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)

		if res.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d: %s", res.Code, res.Body.String())
		}
		if !authorizer.called || !lookup.called || !repo.secureCalled {
			t.Fatal("authorisation, lookup and transaction must run")
		}
	})

	t.Run("Unauthorized", func(t *testing.T) {
		repo := &mockSecureVerificationRepository{
			MockRepository: &MockRepository{},
		}
		lookup := &mockVerifiedUploadLookup{}
		authorizer := &MockCompanyVerificationAuthorizer{allowed: false}
		router := newSecureVerificationTestRouter(repo, lookup, authorizer, 99)

		req := httptest.NewRequest(
			http.MethodPost,
			"/companies/20/verifications/",
			bytes.NewBufferString(`{"verification_type":"insurance","upload_id":77}`),
		)
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)

		if res.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d: %s", res.Code, res.Body.String())
		}
		if lookup.called || repo.secureCalled {
			t.Fatal("unauthorised company request reached upload processing")
		}
	})

	t.Run("RejectLegacyURL", func(t *testing.T) {
		repo := &mockSecureVerificationRepository{
			MockRepository: &MockRepository{},
		}
		lookup := &mockVerifiedUploadLookup{}
		router := newSecureVerificationTestRouter(
			repo, lookup,
			&MockCompanyVerificationAuthorizer{allowed: true},
			12,
		)

		req := httptest.NewRequest(
			http.MethodPost,
			"/companies/20/verifications/",
			bytes.NewBufferString(`{"verification_type":"insurance","document_url":"https://example.com/document.pdf"}`),
		)
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)

		if res.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d: %s", res.Code, res.Body.String())
		}
		if lookup.called || repo.secureCalled {
			t.Fatal("legacy company URL reached upload processing")
		}
	})
}
