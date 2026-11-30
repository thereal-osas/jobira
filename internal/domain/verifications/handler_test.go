package verifications

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/rodrigueghenda/jobira/internal/platform/kycstorage"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
)

func verificationsTestAuth(
	userID uint,
	role string,
) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				ctx := identity.WithUser(
					r.Context(),
					identity.UserIdentity{
						UserID: userID,
						Email:  "test@example.com",
						Role:   role,
					},
				)

				next.ServeHTTP(
					w,
					r.WithContext(ctx),
				)
			},
		)
	}
}

func verificationsPassthroughAdmin(
	next http.Handler,
) http.Handler {
	return next
}

func newVerificationTestRouter(
	repo *MockRepository,
	userID uint,
	role string,
) *chi.Mux {
	service := NewService(repo)
	handler := NewHandler(service)

	router := chi.NewRouter()

	RegisterRoutes(
		router,
		handler,
		verificationsTestAuth(userID, role),
		verificationsPassthroughAdmin,
	)

	return router
}

func TestHandler_NewHandler(t *testing.T) {
	service := NewService(
		&MockRepository{},
	)

	handler := NewHandler(service)

	if handler == nil {
		t.Fatal("expected handler")
	}

	if handler.service != service {
		t.Fatal("expected service assigned")
	}
}

func TestHandler_Create_Success(t *testing.T) {
	repo := &mockSecureVerificationRepository{
		MockRepository: &MockRepository{},
	}

	lookup := &mockVerifiedUploadLookup{
		record: &kycstorage.UploadRecord{
			ID:          55,
			OwnerType:   "users",
			OwnerID:     5,
			RequestedBy: 5,
			ObjectKey:   "kyc/users/5/document.pdf",
			VersionID:   "version-1",
			Status:      kycstorage.UploadStatusVerified,
			ExpiresAt:   time.Now().Add(time.Hour),
		},
	}

	service := NewService(repo)
	service.SetVerifiedUploadLookup(lookup)

	router := chi.NewRouter()
	RegisterRoutes(
		router,
		NewHandler(service),
		verificationsTestAuth(5, "cleaner"),
		verificationsPassthroughAdmin,
	)

	req := httptest.NewRequest(
		http.MethodPost,
		"/verifications/",
		bytes.NewBufferString(`{
            "verification_type":"dbs_check",
            "upload_id":55
        }`),
	)

	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)

	if res.Code != http.StatusCreated {
		t.Fatalf("expected 201 got %d: %s", res.Code, res.Body.String())
	}

	if !lookup.called || !repo.secureCalled {
		t.Fatal("expected verified upload lookup and secure creation")
	}

	if lookup.uploadID != 55 ||
		lookup.ownerType != "users" ||
		lookup.ownerID != 5 ||
		lookup.requestedBy != 5 {
		t.Fatal("incorrect verified upload ownership")
	}

	created := repo.lastRequest
	if created == nil {
		t.Fatal("expected verification request created")
	}

	if created.UserID != 5 || created.Status != StatusPending {
		t.Fatal("incorrect verification request")
	}

	if created.DocumentURL != "" {
		t.Fatal("private document URL must not be exposed")
	}

	if repo.MockRepository.createdRequest != nil {
		t.Fatal("legacy Create must not be called")
	}
}
func TestHandler_Create_Unauthorized(t *testing.T) {
	handler := NewHandler(
		NewService(
			&MockRepository{},
		),
	)

	req := httptest.NewRequest(
		http.MethodPost,
		"/verifications/",
		bytes.NewBufferString(`{}`),
	)

	res := httptest.NewRecorder()

	handler.Create(res, req)

	if res.Code != http.StatusUnauthorized {
		t.Fatalf(
			"expected 401 got %d",
			res.Code,
		)
	}
}

func TestHandler_Create_InvalidBody(t *testing.T) {
	router := newVerificationTestRouter(
		&MockRepository{},
		1,
		"cleaner",
	)

	req := httptest.NewRequest(
		http.MethodPost,
		"/verifications/",
		bytes.NewBufferString("{bad"),
	)

	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusBadRequest {
		t.Fatalf(
			"expected 400 got %d",
			res.Code,
		)
	}
}

func TestHandler_Create_InvalidInput(t *testing.T) {
	router := newVerificationTestRouter(
		&MockRepository{},
		1,
		"cleaner",
	)

	req := httptest.NewRequest(
		http.MethodPost,
		"/verifications/",
		bytes.NewBufferString(`{
			"verification_type":"",
			"document_url":""
		}`),
	)

	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusBadRequest {
		t.Fatalf(
			"expected 400 got %d",
			res.Code,
		)
	}
}

func TestHandler_Create_InvalidVerificationType(
	t *testing.T,
) {
	router := newVerificationTestRouter(
		&MockRepository{},
		1,
		"cleaner",
	)

	req := httptest.NewRequest(
		http.MethodPost,
		"/verifications/",
		bytes.NewBufferString(`{
			"verification_type":"passport_magic",
			"document_url":"https://test/doc"
		}`),
	)

	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusBadRequest {
		t.Fatalf(
			"expected 400 got %d",
			res.Code,
		)
	}
}

func TestHandler_Create_ServiceError(t *testing.T) {
	repo := &mockSecureVerificationRepository{
		MockRepository: &MockRepository{},
		secureErr:      errors.New("database failed"),
	}

	lookup := &mockVerifiedUploadLookup{
		record: &kycstorage.UploadRecord{
			ID:          55,
			OwnerType:   "users",
			OwnerID:     1,
			RequestedBy: 1,
			ObjectKey:   "kyc/users/1/document.pdf",
			VersionID:   "version-1",
			Status:      kycstorage.UploadStatusVerified,
			ExpiresAt:   time.Now().Add(time.Hour),
		},
	}

	service := NewService(repo)
	service.SetVerifiedUploadLookup(lookup)

	router := chi.NewRouter()

	RegisterRoutes(
		router,
		NewHandler(service),
		verificationsTestAuth(1, "cleaner"),
		verificationsPassthroughAdmin,
	)

	req := httptest.NewRequest(
		http.MethodPost,
		"/verifications/",
		bytes.NewBufferString(`{
            "verification_type":"id_check",
            "upload_id":55
        }`),
	)

	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)

	if res.Code != http.StatusInternalServerError {
		t.Fatalf(
			"expected 500 got %d: %s",
			res.Code,
			res.Body.String(),
		)
	}

	if !lookup.called || !repo.secureCalled {
		t.Fatal("expected secure upload lookup and repository call")
	}

	if repo.MockRepository.createdRequest != nil {
		t.Fatal("legacy repository Create must not be called")
	}
}
func TestHandler_GetByID_Success(t *testing.T) {
	repo := &MockRepository{
		request: &VerificationRequest{
			ID:               10,
			UserID:           5,
			VerificationType: "dbs_check",
			Status:           "pending",
		},
	}

	router := newVerificationTestRouter(
		repo,
		5,
		"cleaner",
	)

	req := httptest.NewRequest(
		http.MethodGet,
		"/verifications/10",
		nil,
	)

	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusOK {
		t.Fatalf(
			"expected 200 got %d: %s",
			res.Code,
			res.Body.String(),
		)
	}

	var request VerificationRequest

	if err := json.NewDecoder(
		res.Body,
	).Decode(&request); err != nil {
		t.Fatalf(
			"failed decoding response: %v",
			err,
		)
	}

	if request.ID != 10 {
		t.Fatalf(
			"expected ID 10 got %d",
			request.ID,
		)
	}
}

func TestHandler_GetByID_Unauthorized(t *testing.T) {
	handler := NewHandler(
		NewService(
			&MockRepository{},
		),
	)

	req := httptest.NewRequest(
		http.MethodGet,
		"/verifications/10",
		nil,
	)

	res := httptest.NewRecorder()

	handler.GetByID(res, req)

	if res.Code != http.StatusUnauthorized {
		t.Fatalf(
			"expected 401 got %d",
			res.Code,
		)
	}
}

func TestHandler_GetByID_InvalidID(t *testing.T) {
	router := newVerificationTestRouter(
		&MockRepository{},
		1,
		"cleaner",
	)

	tests := []string{
		"/verifications/abc",
		"/verifications/0",
	}

	for _, path := range tests {
		t.Run(path, func(t *testing.T) {
			req := httptest.NewRequest(
				http.MethodGet,
				path,
				nil,
			)

			res := httptest.NewRecorder()

			router.ServeHTTP(res, req)

			if res.Code != http.StatusBadRequest {
				t.Fatalf(
					"expected 400 got %d",
					res.Code,
				)
			}
		})
	}
}

func TestHandler_GetByID_NotFound(t *testing.T) {
	router := newVerificationTestRouter(
		&MockRepository{
			getByIDErr: ErrVerificationNotFound,
		},
		1,
		"cleaner",
	)

	req := httptest.NewRequest(
		http.MethodGet,
		"/verifications/10",
		nil,
	)

	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusNotFound {
		t.Fatalf(
			"expected 404 got %d",
			res.Code,
		)
	}
}

func TestHandler_GetByID_Forbidden(t *testing.T) {
	router := newVerificationTestRouter(
		&MockRepository{
			request: &VerificationRequest{
				ID:     10,
				UserID: 99,
			},
		},
		1,
		"cleaner",
	)

	req := httptest.NewRequest(
		http.MethodGet,
		"/verifications/10",
		nil,
	)

	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusForbidden {
		t.Fatalf(
			"expected 403 got %d",
			res.Code,
		)
	}
}

func TestHandler_GetByID_ServiceError(t *testing.T) {
	router := newVerificationTestRouter(
		&MockRepository{
			getByIDErr: errors.New("database failed"),
		},
		1,
		"cleaner",
	)

	req := httptest.NewRequest(
		http.MethodGet,
		"/verifications/10",
		nil,
	)

	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusInternalServerError {
		t.Fatalf(
			"expected 500 got %d",
			res.Code,
		)
	}
}

func TestHandler_ListMine_Success(t *testing.T) {
	repo := &MockRepository{
		requests: []VerificationRequest{
			{
				ID:     1,
				UserID: 5,
			},
		},
	}

	router := newVerificationTestRouter(
		repo,
		5,
		"cleaner",
	)

	req := httptest.NewRequest(
		http.MethodGet,
		"/verifications/me",
		nil,
	)

	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusOK {
		t.Fatalf(
			"expected 200 got %d",
			res.Code,
		)
	}

	var requests []VerificationRequest

	if err := json.NewDecoder(
		res.Body,
	).Decode(&requests); err != nil {
		t.Fatalf(
			"failed decoding response: %v",
			err,
		)
	}

	if len(requests) != 1 {
		t.Fatalf(
			"expected one request got %d",
			len(requests),
		)
	}
}

func TestHandler_ListMine_Unauthorized(t *testing.T) {
	handler := NewHandler(
		NewService(
			&MockRepository{},
		),
	)

	req := httptest.NewRequest(
		http.MethodGet,
		"/verifications/me",
		nil,
	)

	res := httptest.NewRecorder()

	handler.ListMine(res, req)

	if res.Code != http.StatusUnauthorized {
		t.Fatalf(
			"expected 401 got %d",
			res.Code,
		)
	}
}

func TestHandler_ListMine_ServiceError(t *testing.T) {
	router := newVerificationTestRouter(
		&MockRepository{
			listByUserErr: errors.New(
				"database failed",
			),
		},
		5,
		"cleaner",
	)

	req := httptest.NewRequest(
		http.MethodGet,
		"/verifications/me",
		nil,
	)

	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusInternalServerError {
		t.Fatalf(
			"expected 500 got %d",
			res.Code,
		)
	}
}

func TestHandler_ListAll_Success(t *testing.T) {
	repo := &MockRepository{
		requests: []VerificationRequest{
			{
				ID: 1,
			},
			{
				ID: 2,
			},
		},
	}

	router := newVerificationTestRouter(
		repo,
		1,
		"admin",
	)

	req := httptest.NewRequest(
		http.MethodGet,
		"/admin/verifications/",
		nil,
	)

	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusOK {
		t.Fatalf(
			"expected 200 got %d",
			res.Code,
		)
	}
}

func TestHandler_ListAll_ServiceError(t *testing.T) {
	router := newVerificationTestRouter(
		&MockRepository{
			listAllErr: errors.New("database failed"),
		},
		1,
		"admin",
	)

	req := httptest.NewRequest(
		http.MethodGet,
		"/admin/verifications/",
		nil,
	)

	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusInternalServerError {
		t.Fatalf(
			"expected 500 got %d",
			res.Code,
		)
	}
}

func TestHandler_ListPending_Success(t *testing.T) {
	repo := &MockRepository{
		requests: []VerificationRequest{
			{
				ID:     1,
				Status: "pending",
			},
		},
	}

	router := newVerificationTestRouter(
		repo,
		1,
		"admin",
	)

	req := httptest.NewRequest(
		http.MethodGet,
		"/admin/verifications/pending",
		nil,
	)

	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusOK {
		t.Fatalf(
			"expected 200 got %d",
			res.Code,
		)
	}
}

func TestHandler_ListPending_ServiceError(
	t *testing.T,
) {
	router := newVerificationTestRouter(
		&MockRepository{
			listPendingErr: errors.New(
				"database failed",
			),
		},
		1,
		"admin",
	)

	req := httptest.NewRequest(
		http.MethodGet,
		"/admin/verifications/pending",
		nil,
	)

	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusInternalServerError {
		t.Fatalf(
			"expected 500 got %d",
			res.Code,
		)
	}
}

func TestHandler_Review_Success(t *testing.T) {
	repo := &MockRepository{
		request: &VerificationRequest{
			ID:     10,
			UserID: 5,
			Status: "approved",
		},
	}

	router := newVerificationTestRouter(
		repo,
		99,
		"admin",
	)

	req := httptest.NewRequest(
		http.MethodPatch,
		"/admin/verifications/10",
		bytes.NewBufferString(`{
			"status":"approved",
			"admin_notes":"verified"
		}`),
	)

	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusOK {
		t.Fatalf(
			"expected 200 got %d: %s",
			res.Code,
			res.Body.String(),
		)
	}

	if repo.lastReviewRequestID != 10 {
		t.Fatalf(
			"expected request ID 10 got %d",
			repo.lastReviewRequestID,
		)
	}

	if repo.lastReviewAdminID != 99 {
		t.Fatalf(
			"expected admin ID 99 got %d",
			repo.lastReviewAdminID,
		)
	}
}

func TestHandler_Review_Unauthorized(t *testing.T) {
	handler := NewHandler(
		NewService(
			&MockRepository{},
		),
	)

	req := httptest.NewRequest(
		http.MethodPatch,
		"/admin/verifications/10",
		bytes.NewBufferString(`{}`),
	)

	res := httptest.NewRecorder()

	handler.Review(res, req)

	if res.Code != http.StatusUnauthorized {
		t.Fatalf(
			"expected 401 got %d",
			res.Code,
		)
	}
}

func TestHandler_Review_InvalidID(t *testing.T) {
	router := newVerificationTestRouter(
		&MockRepository{},
		99,
		"admin",
	)

	tests := []string{
		"/admin/verifications/abc",
		"/admin/verifications/0",
	}

	for _, path := range tests {
		t.Run(path, func(t *testing.T) {
			req := httptest.NewRequest(
				http.MethodPatch,
				path,
				bytes.NewBufferString(`{
					"status":"approved"
				}`),
			)

			res := httptest.NewRecorder()

			router.ServeHTTP(res, req)

			if res.Code != http.StatusBadRequest {
				t.Fatalf(
					"expected 400 got %d",
					res.Code,
				)
			}
		})
	}
}

func TestHandler_Review_InvalidBody(t *testing.T) {
	router := newVerificationTestRouter(
		&MockRepository{},
		99,
		"admin",
	)

	req := httptest.NewRequest(
		http.MethodPatch,
		"/admin/verifications/10",
		bytes.NewBufferString("{bad"),
	)

	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusBadRequest {
		t.Fatalf(
			"expected 400 got %d",
			res.Code,
		)
	}
}

func TestHandler_Review_InvalidStatus(t *testing.T) {
	router := newVerificationTestRouter(
		&MockRepository{},
		99,
		"admin",
	)

	req := httptest.NewRequest(
		http.MethodPatch,
		"/admin/verifications/10",
		bytes.NewBufferString(`{
			"status":"maybe",
			"admin_notes":"test"
		}`),
	)

	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusBadRequest {
		t.Fatalf(
			"expected 400 got %d",
			res.Code,
		)
	}
}

func TestHandler_Review_NotFound(t *testing.T) {
	router := newVerificationTestRouter(
		&MockRepository{
			reviewErr: ErrVerificationNotFound,
		},
		99,
		"admin",
	)

	req := httptest.NewRequest(
		http.MethodPatch,
		"/admin/verifications/10",
		bytes.NewBufferString(`{
			"status":"approved",
			"admin_notes":"verified"
		}`),
	)

	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusNotFound {
		t.Fatalf(
			"expected 404 got %d",
			res.Code,
		)
	}
}

func TestHandler_Review_ServiceError(t *testing.T) {
	router := newVerificationTestRouter(
		&MockRepository{
			reviewErr: errors.New("database failed"),
		},
		99,
		"admin",
	)

	req := httptest.NewRequest(
		http.MethodPatch,
		"/admin/verifications/10",
		bytes.NewBufferString(`{
			"status":"approved"
		}`),
	)

	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusInternalServerError {
		t.Fatalf(
			"expected 500 got %d",
			res.Code,
		)
	}
}

func TestParseIDParam_Valid(t *testing.T) {
	router := chi.NewRouter()

	router.Get(
		"/test/{requestID}",
		func(w http.ResponseWriter, r *http.Request) {
			id, err := parseIDParam(
				r,
				"requestID",
			)

			if err != nil {
				t.Fatalf(
					"unexpected error: %v",
					err,
				)
			}

			if id != 25 {
				t.Fatalf(
					"expected 25 got %d",
					id,
				)
			}

			w.WriteHeader(http.StatusOK)
		},
	)

	req := httptest.NewRequest(
		http.MethodGet,
		"/test/25",
		nil,
	)

	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusOK {
		t.Fatalf(
			"expected 200 got %d",
			res.Code,
		)
	}
}

func TestHandler_Review_RejectsExpiredEvidence(t *testing.T) {
	repo := &MockRepository{}

	router := newVerificationTestRouter(
		repo,
		99,
		"admin",
	)

	body := `{
		"status": "approved",
		"admin_notes": "Evidence reviewed",
		"expires_at": "2020-01-01T00:00:00Z",
		"verification_method": "manual_review",
		"evidence_reference": "evidence-ref-123"
	}`

	req := httptest.NewRequest(
		http.MethodPatch,
		"/admin/verifications/10",
		bytes.NewBufferString(body),
	)

	req.Header.Set("Content-Type", "application/json")

	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusBadRequest {
		t.Fatalf(
			"expected HTTP 400, got %d: %s",
			res.Code,
			res.Body.String(),
		)
	}

	if repo.lastReviewStatus != "" {
		t.Fatal("repository Review should not be called for expired evidence")
	}
}

func TestHandler_CreateCompanyVerification_Success(t *testing.T) {
	repo := &mockSecureVerificationRepository{
		MockRepository: &MockRepository{},
	}

	lookup := &mockVerifiedUploadLookup{
		record: &kycstorage.UploadRecord{
			ID:          77,
			OwnerType:   "companies",
			OwnerID:     12,
			RequestedBy: 5,
			ObjectKey:   "kyc/companies/12/document.pdf",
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

	router := chi.NewRouter()

	RegisterRoutes(
		router,
		NewHandler(service),
		verificationsTestAuth(5, "company"),
		verificationsPassthroughAdmin,
	)

	req := httptest.NewRequest(
		http.MethodPost,
		"/companies/12/verifications/",
		bytes.NewBufferString(`{
            "verification_type":"insurance",
            "upload_id":77
        }`),
	)

	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)

	if res.Code != http.StatusCreated {
		t.Fatalf(
			"expected 201, got %d: %s",
			res.Code,
			res.Body.String(),
		)
	}

	if !authorizer.called {
		t.Fatal("expected company permission check")
	}

	if authorizer.lastCompanyID != 12 ||
		authorizer.lastUserID != 5 {
		t.Fatal("incorrect company authorisation arguments")
	}

	if !lookup.called ||
		lookup.uploadID != 77 ||
		lookup.ownerType != "companies" ||
		lookup.ownerID != 12 ||
		lookup.requestedBy != 5 {
		t.Fatal("incorrect verified upload ownership")
	}

	if !repo.secureCalled {
		t.Fatal("secure repository transaction was not called")
	}

	created := repo.lastRequest
	if created == nil {
		t.Fatal("expected verification record to be created")
	}

	if created.CompanyID == nil || *created.CompanyID != 12 {
		t.Fatal("expected company ID 12")
	}

	if created.SubmittedBy == nil || *created.SubmittedBy != 5 {
		t.Fatal("expected authenticated user ID 5 as submitter")
	}

	if created.UserID != 0 {
		t.Fatal("company verification must not have an individual owner")
	}

	if created.Status != StatusPending {
		t.Fatalf("expected pending status, got %q", created.Status)
	}

	if created.DocumentURL != "" {
		t.Fatal("private document URL must not be exposed")
	}

	if repo.MockRepository.createdRequest != nil {
		t.Fatal("legacy repository Create must not be called")
	}
}
func TestHandler_CreateCompanyVerification_Forbidden(t *testing.T) {
	repo := &MockRepository{}

	authorizer := &MockCompanyVerificationAuthorizer{
		allowed: false,
	}

	service := NewService(repo)
	service.SetCompanyVerificationAuthorizer(authorizer)

	handler := NewHandler(service)
	router := chi.NewRouter()

	RegisterRoutes(
		router,
		handler,
		verificationsTestAuth(99, "cleaner"),
		verificationsPassthroughAdmin,
	)

	req := httptest.NewRequest(
		http.MethodPost,
		"/companies/12/verifications/",
		bytes.NewBufferString(`{
			"verification_type": "insurance",
			"upload_id": 77
		}`),
	)

	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)

	if res.Code != http.StatusForbidden {
		t.Fatalf(
			"expected 403, got %d: %s",
			res.Code,
			res.Body.String(),
		)
	}

	if !authorizer.called {
		t.Fatal("expected company permission check")
	}

	if authorizer.lastCompanyID != 12 ||
		authorizer.lastUserID != 99 {
		t.Fatal("incorrect company authorisation arguments")
	}

	if repo.createdRequest != nil {
		t.Fatal("unauthorised user must not create verification records")
	}
}

func TestHandler_CreateCompanyVerification_InvalidCompanyID(t *testing.T) {
	repo := &MockRepository{}

	authorizer := &MockCompanyVerificationAuthorizer{
		allowed: true,
	}

	service := NewService(repo)
	service.SetCompanyVerificationAuthorizer(authorizer)

	handler := NewHandler(service)
	router := chi.NewRouter()

	RegisterRoutes(
		router,
		handler,
		verificationsTestAuth(5, "company"),
		verificationsPassthroughAdmin,
	)

	req := httptest.NewRequest(
		http.MethodPost,
		"/companies/invalid/verifications/",
		bytes.NewBufferString(`{
			"verification_type": "insurance",
			"document_url": "private/company-insurance.pdf"
		}`),
	)

	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)

	if res.Code != http.StatusBadRequest {
		t.Fatalf(
			"expected 400, got %d: %s",
			res.Code,
			res.Body.String(),
		)
	}

	if authorizer.called {
		t.Fatal("invalid company ID must not trigger authorisation lookup")
	}

	if repo.createdRequest != nil {
		t.Fatal("invalid company ID must not create a verification record")
	}
}

func TestHandler_CreateCompanyVerification_InvalidBody(t *testing.T) {
	repo := &MockRepository{}

	authorizer := &MockCompanyVerificationAuthorizer{
		allowed: true,
	}

	service := NewService(repo)
	service.SetCompanyVerificationAuthorizer(authorizer)

	handler := NewHandler(service)
	router := chi.NewRouter()

	RegisterRoutes(
		router,
		handler,
		verificationsTestAuth(5, "company"),
		verificationsPassthroughAdmin,
	)

	req := httptest.NewRequest(
		http.MethodPost,
		"/companies/12/verifications/",
		bytes.NewBufferString(`{"verification_type":`),
	)

	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)

	if res.Code != http.StatusBadRequest {
		t.Fatalf(
			"expected 400, got %d: %s",
			res.Code,
			res.Body.String(),
		)
	}

	if authorizer.called {
		t.Fatal("invalid JSON must not trigger company authorisation")
	}

	if repo.createdRequest != nil {
		t.Fatal("invalid JSON must not create a verification record")
	}
}

func TestHandler_CreateCompanyVerification_Unauthorized(t *testing.T) {
	repo := &MockRepository{}

	authorizer := &MockCompanyVerificationAuthorizer{
		allowed: true,
	}

	service := NewService(repo)
	service.SetCompanyVerificationAuthorizer(authorizer)

	handler := NewHandler(service)

	req := httptest.NewRequest(
		http.MethodPost,
		"/companies/12/verifications/",
		bytes.NewBufferString(`{
			"verification_type": "insurance",
			"document_url": "private/company-insurance.pdf"
		}`),
	)

	res := httptest.NewRecorder()

	// Call the handler directly without injecting an identity.
	handler.CreateCompanyVerification(res, req)

	if res.Code != http.StatusUnauthorized {
		t.Fatalf(
			"expected 401, got %d: %s",
			res.Code,
			res.Body.String(),
		)
	}

	if authorizer.called {
		t.Fatal("unauthenticated request must not trigger authorisation")
	}

	if repo.createdRequest != nil {
		t.Fatal("unauthenticated request must not create a verification record")
	}
}

func TestHandler_ListCompanyVerifications_Success(t *testing.T) {
	companyID := uint(12)
	submittedBy := uint(5)

	repo := &MockRepository{
		requests: []VerificationRequest{
			{
				ID:               20,
				CompanyID:        &companyID,
				SubmittedBy:      &submittedBy,
				VerificationType: VerificationTypeInsurance,
				Status:           StatusPending,
			},
		},
	}

	authorizer := &MockCompanyVerificationAuthorizer{
		allowed: true,
	}

	service := NewService(repo)
	service.SetCompanyVerificationAuthorizer(authorizer)

	router := chi.NewRouter()

	RegisterRoutes(
		router,
		NewHandler(service),
		verificationsTestAuth(5, "company"),
		verificationsPassthroughAdmin,
	)

	req := httptest.NewRequest(
		http.MethodGet,
		"/companies/12/verifications/",
		nil,
	)

	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)

	if res.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", res.Code, res.Body.String())
	}

	if !authorizer.called ||
		authorizer.lastCompanyID != 12 ||
		authorizer.lastUserID != 5 {
		t.Fatal("expected company authorisation for company 12 and user 5")
	}

	if !repo.listByCompanyCalled {
		t.Fatal("expected company verification repository to be queried")
	}

	var requests []VerificationRequest
	if err := json.Unmarshal(res.Body.Bytes(), &requests); err != nil {
		t.Fatalf("invalid JSON response: %v", err)
	}

	if len(requests) != 1 || requests[0].ID != 20 {
		t.Fatalf("unexpected verification history: %+v", requests)
	}

	if requests[0].CompanyID == nil ||
		*requests[0].CompanyID != companyID {
		t.Fatal("incorrect company ownership")
	}
}
func TestHandler_ListCompanyVerifications_Forbidden(t *testing.T) {
	repo := &MockRepository{}

	authorizer := &MockCompanyVerificationAuthorizer{
		allowed: false,
	}

	service := NewService(repo)
	service.SetCompanyVerificationAuthorizer(authorizer)

	router := chi.NewRouter()

	RegisterRoutes(
		router,
		NewHandler(service),
		verificationsTestAuth(99, "cleaner"),
		verificationsPassthroughAdmin,
	)

	req := httptest.NewRequest(
		http.MethodGet,
		"/companies/12/verifications/",
		nil,
	)

	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)

	if res.Code != http.StatusForbidden {
		t.Fatalf(
			"expected 403, got %d: %s",
			res.Code,
			res.Body.String(),
		)
	}

	if !authorizer.called {
		t.Fatal("expected company authorisation check")
	}

	if authorizer.lastCompanyID != 12 ||
		authorizer.lastUserID != 99 {
		t.Fatal("incorrect company authorisation arguments")
	}

	if repo.listByCompanyCalled {
		t.Fatal("unauthorised user must not access verification history")
	}
}
func TestHandler_ListCompanyVerifications_InvalidCompanyID(t *testing.T) {
	repo := &MockRepository{}

	authorizer := &MockCompanyVerificationAuthorizer{
		allowed: true,
	}

	service := NewService(repo)
	service.SetCompanyVerificationAuthorizer(authorizer)

	router := chi.NewRouter()

	RegisterRoutes(
		router,
		NewHandler(service),
		verificationsTestAuth(5, "company"),
		verificationsPassthroughAdmin,
	)

	req := httptest.NewRequest(
		http.MethodGet,
		"/companies/invalid/verifications/",
		nil,
	)

	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)

	if res.Code != http.StatusBadRequest {
		t.Fatalf(
			"expected 400, got %d: %s",
			res.Code,
			res.Body.String(),
		)
	}

	if authorizer.called {
		t.Fatal("invalid company ID must not trigger authorisation")
	}

	if repo.listByCompanyCalled {
		t.Fatal("invalid company ID must not query verification history")
	}
}
func TestHandler_ListCompanyVerifications_Unauthorized(t *testing.T) {
	repo := &MockRepository{}

	authorizer := &MockCompanyVerificationAuthorizer{
		allowed: true,
	}

	service := NewService(repo)
	service.SetCompanyVerificationAuthorizer(authorizer)

	handler := NewHandler(service)

	req := httptest.NewRequest(
		http.MethodGet,
		"/companies/12/verifications/",
		nil,
	)

	res := httptest.NewRecorder()

	// Call the handler directly without injecting an identity.
	handler.ListCompanyVerifications(res, req)

	if res.Code != http.StatusUnauthorized {
		t.Fatalf(
			"expected 401, got %d: %s",
			res.Code,
			res.Body.String(),
		)
	}

	if authorizer.called {
		t.Fatal("unauthenticated request must not trigger company authorisation")
	}

	if repo.listByCompanyCalled {
		t.Fatal("unauthenticated request must not query verification history")
	}
}
func TestHandler_ListCompanyVerifications_EmptyHistory(t *testing.T) {
	repo := &MockRepository{}

	authorizer := &MockCompanyVerificationAuthorizer{
		allowed: true,
	}

	service := NewService(repo)
	service.SetCompanyVerificationAuthorizer(authorizer)

	router := chi.NewRouter()

	RegisterRoutes(
		router,
		NewHandler(service),
		verificationsTestAuth(5, "company"),
		verificationsPassthroughAdmin,
	)

	req := httptest.NewRequest(
		http.MethodGet,
		"/companies/12/verifications/",
		nil,
	)

	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)

	if res.Code != http.StatusOK {
		t.Fatalf(
			"expected 200, got %d: %s",
			res.Code,
			res.Body.String(),
		)
	}

	if !authorizer.called {
		t.Fatal("expected company authorisation check")
	}

	if !repo.listByCompanyCalled {
		t.Fatal("expected verification history query")
	}

	if got := res.Body.String(); got != "[]\n" && got != "[]" {
		t.Fatalf("expected empty JSON array, got %q", got)
	}
}
