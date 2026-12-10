package verifications

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/rodrigueghenda/jobira/internal/platform/kycstorage"
)

type mockKYCUploadConfirmer struct {
	called      bool
	userID      uint
	companyID   uint
	submittedBy uint
	uploadID    uint
	err         error
}

func (m *mockKYCUploadConfirmer) ConfirmMine(
	ctx context.Context,
	userID uint,
	uploadID uint,
) error {
	m.called = true
	m.userID = userID
	m.uploadID = uploadID
	return m.err
}

func (m *mockKYCUploadConfirmer) ConfirmForCompany(
	ctx context.Context,
	companyID uint,
	submittedBy uint,
	uploadID uint,
) error {
	m.called = true
	m.companyID = companyID
	m.submittedBy = submittedBy
	m.uploadID = uploadID
	return m.err
}

func newKYCConfirmationTestRouter(
	service KYCUploadConfirmer,
	userID uint,
) *chi.Mux {
	router := chi.NewRouter()

	authMiddleware := func(next http.Handler) http.Handler {
		return next
	}

	if userID != 0 {
		authMiddleware = verificationsTestAuth(userID, "cleaner")
	}

	RegisterKYCUploadConfirmationRoutes(
		router,
		NewKYCUploadConfirmationHandler(service),
		authMiddleware,
	)

	return router
}

func performKYCConfirmationRequest(
	router http.Handler,
	path string,
	body string,
) *httptest.ResponseRecorder {
	req := httptest.NewRequest(
		http.MethodPost,
		path,
		strings.NewReader(body),
	)
	req.Header.Set("Content-Type", "application/json")

	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)
	return res
}

func TestKYCConfirmationHTTP_PersonalSuccess(t *testing.T) {
	service := &mockKYCUploadConfirmer{}
	router := newKYCConfirmationTestRouter(service, 12)

	res := performKYCConfirmationRequest(
		router,
		"/verifications/uploads/confirm",
		`{"upload_id":7}`,
	)

	if res.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", res.Code, res.Body.String())
	}

	if !service.called || service.userID != 12 || service.uploadID != 7 {
		t.Fatal("confirmation must use authenticated user and requested upload")
	}
}

func TestKYCConfirmationHTTP_CompanySuccess(t *testing.T) {
	service := &mockKYCUploadConfirmer{}
	router := newKYCConfirmationTestRouter(service, 12)

	res := performKYCConfirmationRequest(
		router,
		"/companies/20/verifications/uploads/confirm",
		`{"upload_id":7}`,
	)

	if res.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", res.Code, res.Body.String())
	}

	if !service.called ||
		service.companyID != 20 ||
		service.submittedBy != 12 ||
		service.uploadID != 7 {
		t.Fatal("company confirmation must preserve company and authenticated user")
	}
}

func TestKYCConfirmationHTTP_RejectUnauthenticated(t *testing.T) {
	for _, path := range []string{
		"/verifications/uploads/confirm",
		"/companies/20/verifications/uploads/confirm",
	} {
		t.Run(path, func(t *testing.T) {
			service := &mockKYCUploadConfirmer{}
			router := newKYCConfirmationTestRouter(service, 0)

			res := performKYCConfirmationRequest(
				router,
				path,
				`{"upload_id":7}`,
			)

			if res.Code != http.StatusUnauthorized || service.called {
				t.Fatalf("expected 401 without service call, got %d", res.Code)
			}
		})
	}
}

func TestKYCConfirmationHTTP_RejectInvalidRequests(t *testing.T) {
	tests := []struct {
		name string
		path string
		body string
	}{
		{"missing upload id", "/verifications/uploads/confirm", `{}`},
		{"zero upload id", "/verifications/uploads/confirm", `{"upload_id":0}`},
		{"unknown owner", "/verifications/uploads/confirm", `{"upload_id":7,"owner_id":99}`},
		{"multiple JSON values", "/verifications/uploads/confirm", `{"upload_id":7}{"upload_id":8}`},
		{"malformed JSON", "/verifications/uploads/confirm", `{"upload_id":`},
		{"negative upload id", "/verifications/uploads/confirm", `{"upload_id":-1}`},
		{"invalid company id", "/companies/abc/verifications/uploads/confirm", `{"upload_id":7}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service := &mockKYCUploadConfirmer{}
			router := newKYCConfirmationTestRouter(service, 12)

			res := performKYCConfirmationRequest(router, tt.path, tt.body)

			if res.Code != http.StatusBadRequest || service.called {
				t.Fatalf("expected 400 without service call, got %d: %s",
					res.Code, res.Body.String())
			}
		})
	}
}

func TestKYCConfirmationHTTP_RejectForbiddenCompany(t *testing.T) {
	service := &mockKYCUploadConfirmer{err: ErrForbidden}
	router := newKYCConfirmationTestRouter(service, 12)

	res := performKYCConfirmationRequest(
		router,
		"/companies/20/verifications/uploads/confirm",
		`{"upload_id":7}`,
	)

	if res.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d: %s", res.Code, res.Body.String())
	}
}

func TestKYCConfirmationHTTP_ErrorMapping(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
	}{
		{"invalid input", ErrInvalidInput, http.StatusBadRequest},
		{"transition conflict", kycstorage.ErrUploadTransition, http.StatusConflict},
		{"document verification failure", kycstorage.ErrDocumentNotVerified, http.StatusUnprocessableEntity},
		{"storage unavailable", kycstorage.ErrNotConfigured, http.StatusServiceUnavailable},
		{"missing upload", kycstorage.ErrPendingUploadNotFound, http.StatusNotFound},
		{"confirmation unavailable", ErrKYCUploadNotConfigured, http.StatusServiceUnavailable},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service := &mockKYCUploadConfirmer{err: tt.err}
			router := newKYCConfirmationTestRouter(service, 12)

			res := performKYCConfirmationRequest(
				router,
				"/verifications/uploads/confirm",
				`{"upload_id":7}`,
			)

			if res.Code != tt.wantStatus {
				t.Fatalf("expected %d, got %d: %s",
					tt.wantStatus, res.Code, res.Body.String())
			}
		})
	}
}
