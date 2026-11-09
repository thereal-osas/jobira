package profilemedia

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/rodrigueghenda/jobira/internal/platform/mediaupload"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
)

type mockFinalizeHTTPService struct {
	forUser func(
		context.Context,
		uint,
		FinalizeMediaRequest,
	) (*ProfileMedia, error)

	forCompany func(
		context.Context,
		uint,
		uint,
		FinalizeMediaRequest,
	) (*ProfileMedia, error)
}

func (m *mockFinalizeHTTPService) ForUser(
	ctx context.Context,
	userID uint,
	req FinalizeMediaRequest,
) (*ProfileMedia, error) {
	if m.forUser != nil {
		return m.forUser(ctx, userID, req)
	}
	return &ProfileMedia{}, nil
}

func (m *mockFinalizeHTTPService) ForCompany(
	ctx context.Context,
	userID uint,
	companyID uint,
	req FinalizeMediaRequest,
) (*ProfileMedia, error) {
	if m.forCompany != nil {
		return m.forCompany(ctx, userID, companyID, req)
	}
	return &ProfileMedia{}, nil
}

func finalizeHTTPRouter(service FinalizeMediaService) http.Handler {
	r := chi.NewRouter()

	authMiddleware := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r)
		})
	}

	RegisterFinalizeRoutes(
		r,
		NewFinalizeHandler(service),
		authMiddleware,
	)

	return r
}

func finalizeHTTPRequest(
	method string,
	path string,
	body string,
	userID uint,
) *http.Request {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	if userID != 0 {
		req = req.WithContext(identity.WithUser(
			req.Context(),
			identity.UserIdentity{
				UserID: userID,
				Role:   "cleaner",
			},
		))
	}

	return req
}

const validFinalizeJSON = `{
	"object_key": "pending/users/42/test.png",
	"media_type": "portfolio",
	"caption": "Kitchen cleaning",
	"sort_order": 0
}`

func TestFinalizeMineSuccess(t *testing.T) {
	called := false

	service := &mockFinalizeHTTPService{
		forUser: func(
			ctx context.Context,
			userID uint,
			req FinalizeMediaRequest,
		) (*ProfileMedia, error) {
			called = true

			if userID != 42 {
				t.Fatalf("expected user 42, got %d", userID)
			}
			if req.ObjectKey != "pending/users/42/test.png" {
				t.Fatalf("unexpected object key: %s", req.ObjectKey)
			}
			if req.MediaType != MediaTypePortfolio {
				t.Fatalf("unexpected media type: %s", req.MediaType)
			}

			return &ProfileMedia{
				MediaType:  MediaTypePortfolio,
				StorageKey: "media/users/42/final.png",
			}, nil
		},
	}

	rec := httptest.NewRecorder()

	finalizeHTTPRouter(service).ServeHTTP(
		rec,
		finalizeHTTPRequest(
			http.MethodPost,
			"/profile-media/me/finalize",
			validFinalizeJSON,
			42,
		),
	)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if !called {
		t.Fatal("expected finalisation service to be called")
	}
}

func TestFinalizeMineUnauthorized(t *testing.T) {
	called := false

	service := &mockFinalizeHTTPService{
		forUser: func(
			context.Context,
			uint,
			FinalizeMediaRequest,
		) (*ProfileMedia, error) {
			called = true
			return &ProfileMedia{}, nil
		},
	}

	rec := httptest.NewRecorder()

	finalizeHTTPRouter(service).ServeHTTP(
		rec,
		finalizeHTTPRequest(
			http.MethodPost,
			"/profile-media/me/finalize",
			validFinalizeJSON,
			0,
		),
	)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
	if called {
		t.Fatal("service must not be called without authentication")
	}
}

func TestFinalizeMineInvalidRequests(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{"invalid JSON", `{`},
		{"unknown field", `{"unexpected":true}`},
		{"multiple objects", validFinalizeJSON + `{}`},
		{"empty object key", `{"object_key":"","media_type":"portfolio"}`},
		{"negative sort order", `{"object_key":"pending/users/42/test.png","media_type":"portfolio","sort_order":-1}`},
		{"invalid media type", `{"object_key":"pending/users/42/test.png","media_type":"unknown"}`},
		{"oversized body", strings.Repeat("x", 5000)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := false

			service := &mockFinalizeHTTPService{
				forUser: func(
					context.Context,
					uint,
					FinalizeMediaRequest,
				) (*ProfileMedia, error) {
					called = true
					return &ProfileMedia{}, nil
				},
			}

			rec := httptest.NewRecorder()

			finalizeHTTPRouter(service).ServeHTTP(
				rec,
				finalizeHTTPRequest(
					http.MethodPost,
					"/profile-media/me/finalize",
					tt.body,
					42,
				),
			)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
			}
			if called {
				t.Fatal("invalid request reached service")
			}
		})
	}
}

func TestFinalizeCompanySuccess(t *testing.T) {
	called := false

	service := &mockFinalizeHTTPService{
		forCompany: func(
			ctx context.Context,
			userID uint,
			companyID uint,
			req FinalizeMediaRequest,
		) (*ProfileMedia, error) {
			called = true

			if userID != 42 || companyID != 7 {
				t.Fatalf("unexpected IDs: user=%d company=%d", userID, companyID)
			}

			if req.MediaType != MediaTypeCompanyLogo {
				t.Fatalf("unexpected media type: %s", req.MediaType)
			}

			return &ProfileMedia{
				MediaType:  MediaTypeCompanyLogo,
				StorageKey: "media/companies/7/logo.png",
			}, nil
		},
	}

	rec := httptest.NewRecorder()

	finalizeHTTPRouter(service).ServeHTTP(
		rec,
		finalizeHTTPRequest(
			http.MethodPost,
			"/profile-media/companies/7/finalize",
			`{"object_key":"pending/companies/7/logo.png","media_type":"company_logo"}`,
			42,
		),
	)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if !called {
		t.Fatal("expected company service call")
	}
}

func TestFinalizeCompanyInvalidID(t *testing.T) {
	service := &mockFinalizeHTTPService{}

	rec := httptest.NewRecorder()

	finalizeHTTPRouter(service).ServeHTTP(
		rec,
		finalizeHTTPRequest(
			http.MethodPost,
			"/profile-media/companies/invalid/finalize",
			validFinalizeJSON,
			42,
		),
	)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestFinalizeCompanyForbidden(t *testing.T) {
	service := &mockFinalizeHTTPService{
		forCompany: func(
			context.Context,
			uint,
			uint,
			FinalizeMediaRequest,
		) (*ProfileMedia, error) {
			return nil, Errforbidden
		},
	}

	rec := httptest.NewRecorder()

	finalizeHTTPRouter(service).ServeHTTP(
		rec,
		finalizeHTTPRequest(
			http.MethodPost,
			"/profile-media/companies/7/finalize",
			`{"object_key":"pending/companies/7/logo.png","media_type":"company_logo"}`,
			42,
		),
	)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestFinalizeServiceErrors(t *testing.T) {
	tests := []struct {
		name   string
		err    error
		status int
	}{
		{"invalid image", mediaupload.ErrInvalidImage, http.StatusBadRequest},
		{"missing S3 version", mediaupload.ErrVersionRequired, http.StatusBadRequest},
		{"portfolio limit", ErrPortfolioLimitReached, http.StatusConflict},
		{"uploads unavailable", ErrUploadNotConfigured, http.StatusServiceUnavailable},
		{"internal error", errors.New("database unavailable"), http.StatusInternalServerError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service := &mockFinalizeHTTPService{
				forUser: func(
					context.Context,
					uint,
					FinalizeMediaRequest,
				) (*ProfileMedia, error) {
					return nil, tt.err
				},
			}

			rec := httptest.NewRecorder()

			finalizeHTTPRouter(service).ServeHTTP(
				rec,
				finalizeHTTPRequest(
					http.MethodPost,
					"/profile-media/me/finalize",
					validFinalizeJSON,
					42,
				),
			)

			if rec.Code != tt.status {
				t.Fatalf(
					"expected %d, got %d: %s",
					tt.status,
					rec.Code,
					rec.Body.String(),
				)
			}

			if tt.status == http.StatusInternalServerError &&
				strings.Contains(rec.Body.String(), "database unavailable") {
				t.Fatal("internal error details leaked to client")
			}
		})
	}
}
