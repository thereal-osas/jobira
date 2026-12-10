package propertyprofiles

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
)

func newPropertyTestRouter() chi.Router {
	r := chi.NewRouter()

	repo := &mockPropertyRepository{}
	service := NewService(repo)
	handler := NewHandler(service)

	RegisterRoutes(r, handler, func(next http.Handler) http.Handler {
		return next
	})

	return r
}

func TestPropertyHTTP_Unauthenticated(t *testing.T) {
	r := newPropertyTestRouter()

	tests := []struct {
		method string
		path   string
		body   string
	}{
		{"POST", "/properties/", `{}`},
		{"GET", "/properties/mine", ""},
		{"GET", "/properties/1", ""},
		{"PUT", "/properties/1", `{}`},
		{"DELETE", "/properties/1", ""},
		{"GET", "/companies/1/properties/", ""},
	}

	for _, tt := range tests {
		t.Run(tt.method+" "+tt.path, func(t *testing.T) {
			req := httptest.NewRequest(
				tt.method,
				tt.path,
				strings.NewReader(tt.body),
			)
			recorder := httptest.NewRecorder()

			r.ServeHTTP(recorder, req)

			if recorder.Code != http.StatusUnauthorized {
				t.Fatalf(
					"expected 401, got %d: %s",
					recorder.Code,
					recorder.Body.String(),
				)
			}
		})
	}
}

func TestPropertyHTTP_InvalidIDs(t *testing.T) {
	r := newPropertyTestRouter()

	tests := []string{
		"/properties/abc",
		"/properties/0",
		"/companies/abc/properties/",
		"/companies/0/properties/",
	}

	for _, path := range tests {
		t.Run(path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			recorder := httptest.NewRecorder()

			r.ServeHTTP(recorder, req)

			// Without authentication, the API must reject the
			// request before exposing property information.
			if recorder.Code != http.StatusUnauthorized {
				t.Fatalf(
					"expected 401, got %d",
					recorder.Code,
				)
			}
		})
	}
}

func propertyAuthenticatedRequest(
	method string,
	path string,
	userID uint,
) *http.Request {
	req := httptest.NewRequest(method, path, nil)

	ctx := identity.WithUser(
		req.Context(),
		identity.UserIdentity{
			UserID: userID,
			Role:   "client",
		},
	)

	return req.WithContext(ctx)
}

func TestPropertyHTTP_AuthenticatedInvalidIDs(t *testing.T) {
	router := newPropertyTestRouter()

	paths := []string{
		"/properties/abc",
		"/properties/0",
		"/companies/abc/properties/",
		"/companies/0/properties/",
	}

	for _, path := range paths {
		t.Run(path, func(t *testing.T) {
			req := propertyAuthenticatedRequest(
				http.MethodGet,
				path,
				42,
			)

			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, req)

			if recorder.Code != http.StatusBadRequest {
				t.Fatalf(
					"expected 400, got %d: %s",
					recorder.Code,
					recorder.Body.String(),
				)
			}
		})
	}
}

func TestPropertyHTTP_OutsiderCannotRead(t *testing.T) {
	router := newPropertyTestRouter()

	req := propertyAuthenticatedRequest(
		http.MethodGet,
		"/properties/999",
		42,
	)

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusNotFound {
		t.Fatalf(
			"expected 404, got %d: %s",
			recorder.Code,
			recorder.Body.String(),
		)
	}
}

func TestPropertyHTTP_OwnershipSecurity(t *testing.T) {
	secret := "Private door access code"
	companyID := uint(5)

	tests := []struct {
		name         string
		property     Property
		companyOwner uint
		requesterID  uint
		wantStatus   int
		wantSecret   bool
	}{
		{
			name: "personal owner allowed",
			property: Property{
				ID:                 1,
				OwnerUserID:        10,
				IsActive:           true,
				AccessInstructions: &secret,
			},
			requesterID: 10,
			wantStatus:  http.StatusOK,
			wantSecret:  true,
		},
		{
			name: "personal outsider denied",
			property: Property{
				ID:                 1,
				OwnerUserID:        10,
				IsActive:           true,
				AccessInstructions: &secret,
			},
			requesterID: 20,
			wantStatus:  http.StatusNotFound,
		},
		{
			name: "current company owner allowed",
			property: Property{
				ID:                 1,
				OwnerUserID:        10,
				CompanyID:          &companyID,
				IsActive:           true,
				AccessInstructions: &secret,
			},
			companyOwner: 30,
			requesterID:  30,
			wantStatus:   http.StatusOK,
			wantSecret:   true,
		},
		{
			name: "former company owner denied",
			property: Property{
				ID:                 1,
				OwnerUserID:        10,
				CompanyID:          &companyID,
				IsActive:           true,
				AccessInstructions: &secret,
			},
			companyOwner: 30,
			requesterID:  10,
			wantStatus:   http.StatusNotFound,
		},
		{
			name: "archived personal property rejected",
			property: Property{
				ID:                 1,
				OwnerUserID:        10,
				IsActive:           false,
				AccessInstructions: &secret,
			},
			requesterID: 10,
			wantStatus:  http.StatusConflict,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &mockPropertyRepository{
				property:     &tt.property,
				companyOwner: tt.companyOwner,
			}

			handler := NewHandler(NewService(repo))
			router := chi.NewRouter()

			router.Get("/properties/{propertyID}", handler.GetByID)

			req := propertyAuthenticatedRequest(
				http.MethodGet,
				"/properties/1",
				tt.requesterID,
			)

			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, req)

			if recorder.Code != tt.wantStatus {
				t.Fatalf(
					"expected HTTP %d, got %d: %s",
					tt.wantStatus,
					recorder.Code,
					recorder.Body.String(),
				)
			}

			containsSecret := strings.Contains(
				recorder.Body.String(),
				secret,
			)

			if containsSecret != tt.wantSecret {
				t.Fatalf(
					"secret visibility mismatch: expected %v, got %v",
					tt.wantSecret,
					containsSecret,
				)
			}
		})
	}
}
