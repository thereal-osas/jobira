package verifications

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestKYCUploadTicketRoutes_Personal(t *testing.T) {
	service := &mockKYCUploadTicketCreator{}
	handler := NewKYCUploadTicketHandler(service)

	router := chi.NewRouter()

	RegisterKYCUploadTicketRoutes(
		router,
		handler,
		verificationsTestAuth(12, "cleaner"),
	)

	req := httptest.NewRequest(
		http.MethodPost,
		"/verifications/uploads/ticket",
		strings.NewReader(`{"content_type":"application/pdf","size_bytes":2048}`),
	)

	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)

	if res.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", res.Code, res.Body.String())
	}

	if !service.called || service.userID != 12 {
		t.Fatal("personal ticket route did not use authenticated user")
	}
}

func TestKYCUploadTicketRoutes_Company(t *testing.T) {
	service := &mockKYCUploadTicketCreator{}
	handler := NewKYCUploadTicketHandler(service)

	router := chi.NewRouter()

	RegisterKYCUploadTicketRoutes(
		router,
		handler,
		verificationsTestAuth(12, "cleaner"),
	)

	req := httptest.NewRequest(
		http.MethodPost,
		"/companies/20/verifications/uploads/ticket",
		strings.NewReader(`{"content_type":"application/pdf","size_bytes":4096}`),
	)

	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)

	if res.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", res.Code, res.Body.String())
	}

	if !service.called || service.companyID != 20 || service.submittedBy != 12 {
		t.Fatal("company ticket route did not preserve company and user identity")
	}
}
