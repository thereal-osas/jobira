package verifications

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
)

type mockKYCUploadTicketCreator struct {
	called      bool
	userID      uint
	companyID   uint
	submittedBy uint
	contentType string
	sizeBytes   int64
	err         error
}

func (m *mockKYCUploadTicketCreator) CreateMine(
	ctx context.Context,
	userID uint,
	contentType string,
	sizeBytes int64,
) (*KYCUploadTicketResult, error) {
	m.called = true
	m.userID = userID
	m.contentType = contentType
	m.sizeBytes = sizeBytes

	if m.err != nil {
		return nil, m.err
	}

	return &KYCUploadTicketResult{
		UploadID:    101,
		UploadURL:   "https://private-upload.example/test",
		ContentType: contentType,
		ExpiresAt:   time.Now().Add(5 * time.Minute),
	}, nil
}

func (m *mockKYCUploadTicketCreator) CreateForCompany(
	ctx context.Context,
	companyID uint,
	submittedBy uint,
	contentType string,
	sizeBytes int64,
) (*KYCUploadTicketResult, error) {
	m.called = true
	m.companyID = companyID
	m.submittedBy = submittedBy
	m.contentType = contentType
	m.sizeBytes = sizeBytes

	if m.err != nil {
		return nil, m.err
	}

	return &KYCUploadTicketResult{
		UploadID:    202,
		UploadURL:   "https://private-upload.example/test",
		ContentType: contentType,
		ExpiresAt:   time.Now().Add(5 * time.Minute),
	}, nil
}

func newKYCUploadTicketTestRouter(
	service KYCUploadTicketCreator,
	userID uint,
) *chi.Mux {
	router := chi.NewRouter()
	handler := NewKYCUploadTicketHandler(service)

	router.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if userID != 0 {
				ctx := identity.WithUser(
					r.Context(),
					identity.UserIdentity{
						UserID: userID,
						Role:   "cleaner",
					},
				)
				r = r.WithContext(ctx)
			}
			next.ServeHTTP(w, r)
		})
	})

	router.Post("/verifications/uploads/ticket", handler.CreateMine)
	router.Post("/companies/{companyID}/verifications/uploads/ticket", handler.CreateForCompany)

	return router
}

func TestKYCUploadTicketHTTP_Personal(t *testing.T) {
	t.Run("Authenticated", func(t *testing.T) {
		service := &mockKYCUploadTicketCreator{}
		router := newKYCUploadTicketTestRouter(service, 12)

		req := httptest.NewRequest(
			http.MethodPost,
			"/verifications/uploads/ticket",
			bytes.NewBufferString(`{"content_type":"application/pdf","size_bytes":2048}`),
		)
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)

		if res.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", res.Code, res.Body.String())
		}
		if !service.called || service.userID != 12 {
			t.Fatal("ticket must belong to authenticated user")
		}
		if service.contentType != "application/pdf" || service.sizeBytes != 2048 {
			t.Fatal("incorrect upload request")
		}
	})

	t.Run("Unauthenticated", func(t *testing.T) {
		service := &mockKYCUploadTicketCreator{}
		router := newKYCUploadTicketTestRouter(service, 0)

		req := httptest.NewRequest(
			http.MethodPost,
			"/verifications/uploads/ticket",
			bytes.NewBufferString(`{"content_type":"application/pdf","size_bytes":2048}`),
		)
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)

		if res.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", res.Code)
		}
		if service.called {
			t.Fatal("unauthenticated request reached service")
		}
	})

	t.Run("RejectUnknownFields", func(t *testing.T) {
		service := &mockKYCUploadTicketCreator{}
		router := newKYCUploadTicketTestRouter(service, 12)

		req := httptest.NewRequest(
			http.MethodPost,
			"/verifications/uploads/ticket",
			bytes.NewBufferString(`{"content_type":"application/pdf","size_bytes":2048,"owner_id":99}`),
		)
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)

		if res.Code != http.StatusBadRequest || service.called {
			t.Fatalf("unknown owner_id must be rejected, got %d", res.Code)
		}
	})
}

func TestKYCUploadTicketHTTP_Company(t *testing.T) {
	t.Run("Authenticated", func(t *testing.T) {
		service := &mockKYCUploadTicketCreator{}
		router := newKYCUploadTicketTestRouter(service, 12)

		req := httptest.NewRequest(
			http.MethodPost,
			"/companies/20/verifications/uploads/ticket",
			bytes.NewBufferString(`{"content_type":"application/pdf","size_bytes":4096}`),
		)
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)

		if res.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", res.Code, res.Body.String())
		}
		if !service.called || service.companyID != 20 || service.submittedBy != 12 {
			t.Fatal("incorrect company or authenticated representative")
		}
	})

	t.Run("Forbidden", func(t *testing.T) {
		service := &mockKYCUploadTicketCreator{err: ErrForbidden}
		router := newKYCUploadTicketTestRouter(service, 99)

		req := httptest.NewRequest(
			http.MethodPost,
			"/companies/20/verifications/uploads/ticket",
			bytes.NewBufferString(`{"content_type":"application/pdf","size_bytes":4096}`),
		)
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)

		if res.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d: %s", res.Code, res.Body.String())
		}
	})

	t.Run("InvalidCompanyID", func(t *testing.T) {
		service := &mockKYCUploadTicketCreator{}
		router := newKYCUploadTicketTestRouter(service, 12)

		req := httptest.NewRequest(
			http.MethodPost,
			"/companies/invalid/verifications/uploads/ticket",
			bytes.NewBufferString(`{"content_type":"application/pdf","size_bytes":4096}`),
		)
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)

		if res.Code != http.StatusBadRequest || service.called {
			t.Fatalf("invalid company ID must be rejected, got %d", res.Code)
		}
	})

	t.Run("Unauthenticated", func(t *testing.T) {
		service := &mockKYCUploadTicketCreator{}
		router := newKYCUploadTicketTestRouter(service, 0)

		req := httptest.NewRequest(
			http.MethodPost,
			"/companies/20/verifications/uploads/ticket",
			bytes.NewBufferString(`{"content_type":"application/pdf","size_bytes":4096}`),
		)
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)

		if res.Code != http.StatusUnauthorized || service.called {
			t.Fatalf("unauthenticated company request must be rejected, got %d", res.Code)
		}
	})
}

// Ensure the mock can propagate ordinary service errors.
var _ = errors.Is
