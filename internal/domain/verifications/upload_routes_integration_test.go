package verifications

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestKYCTicketAndConfirmationRoutesTogether(t *testing.T) {
	ticketService := &mockKYCUploadTicketCreator{}
	confirmationService := &mockKYCUploadConfirmer{}

	router := chi.NewRouter()

	// Register both groups on the same router.
	// This must not panic due to duplicate Chi mounts.
	RegisterKYCUploadTicketRoutes(
		router,
		NewKYCUploadTicketHandler(ticketService),
		verificationsTestAuth(12, "cleaner"),
	)

	RegisterKYCUploadConfirmationRoutes(
		router,
		NewKYCUploadConfirmationHandler(confirmationService),
		verificationsTestAuth(12, "cleaner"),
	)

	tests := []struct {
		name       string
		path       string
		body       string
		wantTicket bool
	}{
		{
			name:       "personal upload ticket",
			path:       "/verifications/uploads/ticket",
			body:       `{"content_type":"application/pdf","size_bytes":2048}`,
			wantTicket: true,
		},
		{
			name: "personal upload confirmation",
			path: "/verifications/uploads/confirm",
			body: `{"upload_id":7}`,
		},
		{
			name:       "company upload ticket",
			path:       "/companies/20/verifications/uploads/ticket",
			body:       `{"content_type":"application/pdf","size_bytes":4096}`,
			wantTicket: true,
		},
		{
			name: "company upload confirmation",
			path: "/companies/20/verifications/uploads/confirm",
			body: `{"upload_id":7}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			*ticketService = mockKYCUploadTicketCreator{}
			*confirmationService = mockKYCUploadConfirmer{}

			req := httptest.NewRequest(
				http.MethodPost,
				tt.path,
				strings.NewReader(tt.body),
			)
			req.Header.Set("Content-Type", "application/json")

			res := httptest.NewRecorder()
			router.ServeHTTP(res, req)

			if res.Code != http.StatusOK {
				t.Fatalf(
					"expected 200, got %d: %s",
					res.Code,
					res.Body.String(),
				)
			}

			if tt.wantTicket {
				if !ticketService.called {
					t.Fatal("ticket service was not called")
				}

				if strings.HasPrefix(tt.path, "/companies/") {
					if ticketService.companyID != 20 ||
						ticketService.submittedBy != 12 {
						t.Fatal("company ticket identity mismatch")
					}
				} else if ticketService.userID != 12 {
					t.Fatal("personal ticket identity mismatch")
				}
			} else {
				if !confirmationService.called ||
					confirmationService.uploadID != 7 {
					t.Fatal("confirmation service was not called correctly")
				}

				if strings.HasPrefix(tt.path, "/companies/") {
					if confirmationService.companyID != 20 ||
						confirmationService.submittedBy != 12 {
						t.Fatal("company confirmation identity mismatch")
					}
				} else if confirmationService.userID != 12 {
					t.Fatal("personal confirmation identity mismatch")
				}
			}
		})
	}
}

func TestKYCTicketAndConfirmationRoutesRequireAuthentication(t *testing.T) {
	ticketService := &mockKYCUploadTicketCreator{}
	confirmationService := &mockKYCUploadConfirmer{}

	router := chi.NewRouter()

	// Simulate an unauthenticated request by passing through
	// without inserting a user identity into the context.
	noAuth := func(next http.Handler) http.Handler {
		return next
	}

	RegisterKYCUploadTicketRoutes(
		router,
		NewKYCUploadTicketHandler(ticketService),
		noAuth,
	)

	RegisterKYCUploadConfirmationRoutes(
		router,
		NewKYCUploadConfirmationHandler(confirmationService),
		noAuth,
	)

	tests := []struct {
		name string
		path string
		body string
	}{
		{
			name: "personal ticket",
			path: "/verifications/uploads/ticket",
			body: `{"content_type":"application/pdf","size_bytes":2048}`,
		},
		{
			name: "personal confirmation",
			path: "/verifications/uploads/confirm",
			body: `{"upload_id":7}`,
		},
		{
			name: "company ticket",
			path: "/companies/20/verifications/uploads/ticket",
			body: `{"content_type":"application/pdf","size_bytes":4096}`,
		},
		{
			name: "company confirmation",
			path: "/companies/20/verifications/uploads/confirm",
			body: `{"upload_id":7}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			*ticketService = mockKYCUploadTicketCreator{}
			*confirmationService = mockKYCUploadConfirmer{}

			req := httptest.NewRequest(
				http.MethodPost,
				tt.path,
				strings.NewReader(tt.body),
			)
			req.Header.Set("Content-Type", "application/json")

			res := httptest.NewRecorder()
			router.ServeHTTP(res, req)

			if res.Code != http.StatusUnauthorized {
				t.Fatalf(
					"expected 401, got %d: %s",
					res.Code,
					res.Body.String(),
				)
			}

			if ticketService.called {
				t.Fatal("unauthenticated request reached ticket service")
			}

			if confirmationService.called {
				t.Fatal("unauthenticated request reached confirmation service")
			}
		})
	}
}

func TestKYCTicketAndConfirmationRoutesRejectZeroUserID(t *testing.T) {
	ticketService := &mockKYCUploadTicketCreator{}
	confirmationService := &mockKYCUploadConfirmer{}

	router := chi.NewRouter()

	// Deliberately insert an identity with UserID = 0.
	// The handlers must reject it.
	zeroUserAuth := verificationsTestAuth(0, "cleaner")

	RegisterKYCUploadTicketRoutes(
		router,
		NewKYCUploadTicketHandler(ticketService),
		zeroUserAuth,
	)

	RegisterKYCUploadConfirmationRoutes(
		router,
		NewKYCUploadConfirmationHandler(confirmationService),
		zeroUserAuth,
	)

	tests := []struct {
		name string
		path string
		body string
	}{
		{
			name: "personal ticket",
			path: "/verifications/uploads/ticket",
			body: `{"content_type":"application/pdf","size_bytes":2048}`,
		},
		{
			name: "personal confirmation",
			path: "/verifications/uploads/confirm",
			body: `{"upload_id":7}`,
		},
		{
			name: "company ticket",
			path: "/companies/20/verifications/uploads/ticket",
			body: `{"content_type":"application/pdf","size_bytes":4096}`,
		},
		{
			name: "company confirmation",
			path: "/companies/20/verifications/uploads/confirm",
			body: `{"upload_id":7}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			*ticketService = mockKYCUploadTicketCreator{}
			*confirmationService = mockKYCUploadConfirmer{}

			req := httptest.NewRequest(
				http.MethodPost,
				tt.path,
				strings.NewReader(tt.body),
			)
			req.Header.Set("Content-Type", "application/json")

			res := httptest.NewRecorder()
			router.ServeHTTP(res, req)

			if res.Code != http.StatusUnauthorized {
				t.Fatalf(
					"expected 401, got %d: %s",
					res.Code,
					res.Body.String(),
				)
			}

			if ticketService.called {
				t.Fatal("zero-user-ID request reached ticket service")
			}

			if confirmationService.called {
				t.Fatal("zero-user-ID request reached confirmation service")
			}
		})
	}
}
