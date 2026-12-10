package admin

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	jobsdomain "github.com/rodrigueghenda/jobira/internal/domain/jobs"
	usersdomain "github.com/rodrigueghenda/jobira/internal/domain/users"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
)

func testAuthMiddleware(
	called *bool,
) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				*called = true
				next.ServeHTTP(w, r)
			},
		)
	}
}

func testAdminOnlyMiddleware(
	called *bool,
) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				*called = true
				next.ServeHTTP(w, r)
			},
		)
	}
}

func testAdminIdentityMiddleware(
	adminID uint,
	called *bool,
) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				*called = true

				ctx := identity.WithUser(
					r.Context(),
					identity.UserIdentity{
						UserID: adminID,
						Role:   "admin",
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

func newAdminRoutesTestHandler() *Handler {
	service := NewService(
		&mockReputationService{},
		&mockUserService{},
		&mockJobService{},
	)

	return NewHandler(service)
}

func TestRegisterRoutes_Dashboard_Success(t *testing.T) {
	handler := newAdminRoutesTestHandler()

	authCalled := false
	adminCalled := false

	router := chi.NewRouter()

	RegisterRoutes(
		router,
		handler,
		testAuthMiddleware(&authCalled),
		testAdminOnlyMiddleware(&adminCalled),
	)

	req := httptest.NewRequest(
		http.MethodGet,
		"/admin/dashboard",
		nil,
	)

	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusOK,
			rec.Code,
			rec.Body.String(),
		)
	}

	if !authCalled {
		t.Fatal(
			"expected auth middleware to be called",
		)
	}

	if !adminCalled {
		t.Fatal(
			"expected admin-only middleware to be called",
		)
	}
}

func TestRegisterRoutes_Dashboard_MethodNotAllowed(t *testing.T) {
	handler := newAdminRoutesTestHandler()

	authCalled := false
	adminCalled := false

	router := chi.NewRouter()

	RegisterRoutes(
		router,
		handler,
		testAuthMiddleware(&authCalled),
		testAdminOnlyMiddleware(&adminCalled),
	)

	req := httptest.NewRequest(
		http.MethodPost,
		"/admin/dashboard",
		nil,
	)

	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusMethodNotAllowed,
			rec.Code,
		)
	}
}

func TestRegisterRoutes_NotFound(t *testing.T) {
	handler := newAdminRoutesTestHandler()

	authCalled := false
	adminCalled := false

	router := chi.NewRouter()

	RegisterRoutes(
		router,
		handler,
		testAuthMiddleware(&authCalled),
		testAdminOnlyMiddleware(&adminCalled),
	)

	req := httptest.NewRequest(
		http.MethodGet,
		"/admin",
		nil,
	)

	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusNotFound,
			rec.Code,
		)
	}
}

func TestRegisterRoutes_AuthMiddlewareCanBlock(t *testing.T) {
	handler := newAdminRoutesTestHandler()

	authMiddleware := func(
		next http.Handler,
	) http.Handler {
		return http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				http.Error(
					w,
					"unauthorized",
					http.StatusUnauthorized,
				)
			},
		)
	}

	adminCalled := false

	router := chi.NewRouter()

	RegisterRoutes(
		router,
		handler,
		authMiddleware,
		testAdminOnlyMiddleware(&adminCalled),
	)

	req := httptest.NewRequest(
		http.MethodGet,
		"/admin/dashboard",
		nil,
	)

	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusUnauthorized,
			rec.Code,
		)
	}

	if adminCalled {
		t.Fatal(
			"admin middleware should not run when auth blocks request",
		)
	}
}

func TestRegisterRoutes_AdminMiddlewareCanBlock(t *testing.T) {
	handler := newAdminRoutesTestHandler()

	authCalled := false

	adminMiddleware := func(
		next http.Handler,
	) http.Handler {
		return http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				http.Error(
					w,
					"forbidden",
					http.StatusForbidden,
				)
			},
		)
	}

	router := chi.NewRouter()

	RegisterRoutes(
		router,
		handler,
		testAuthMiddleware(&authCalled),
		adminMiddleware,
	)

	req := httptest.NewRequest(
		http.MethodGet,
		"/admin/dashboard",
		nil,
	)

	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusForbidden,
			rec.Code,
		)
	}

	if !authCalled {
		t.Fatal(
			"expected auth middleware to run before admin middleware",
		)
	}
}

func TestRegisterRoutes_ReputationLeaderboard_Success(t *testing.T) {
	handler := newAdminRoutesTestHandler()

	authCalled := false
	adminCalled := false

	router := chi.NewRouter()

	RegisterRoutes(
		router,
		handler,
		testAuthMiddleware(&authCalled),
		testAdminOnlyMiddleware(&adminCalled),
	)

	req := httptest.NewRequest(
		http.MethodGet,
		"/admin/reputation/leaderboard",
		nil,
	)

	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusOK,
			rec.Code,
			rec.Body.String(),
		)
	}

	if !authCalled {
		t.Fatal(
			"expected auth middleware to be called",
		)
	}

	if !adminCalled {
		t.Fatal(
			"expected admin-only middleware to be called",
		)
	}
}

func TestRegisterRoutes_ReputationLeaderboard_MethodNotAllowed(t *testing.T) {
	handler := newAdminRoutesTestHandler()

	authCalled := false
	adminCalled := false

	router := chi.NewRouter()

	RegisterRoutes(
		router,
		handler,
		testAuthMiddleware(&authCalled),
		testAdminOnlyMiddleware(&adminCalled),
	)

	req := httptest.NewRequest(
		http.MethodPost,
		"/admin/reputation/leaderboard",
		nil,
	)

	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusMethodNotAllowed,
			rec.Code,
		)
	}
}

func TestRegisterRoutes_ReputationLeaderboard_AuthCanBlock(t *testing.T) {
	handler := newAdminRoutesTestHandler()

	authMiddleware := func(
		next http.Handler,
	) http.Handler {
		return http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				http.Error(
					w,
					"unauthorized",
					http.StatusUnauthorized,
				)
			},
		)
	}

	adminCalled := false

	router := chi.NewRouter()

	RegisterRoutes(
		router,
		handler,
		authMiddleware,
		testAdminOnlyMiddleware(&adminCalled),
	)

	req := httptest.NewRequest(
		http.MethodGet,
		"/admin/reputation/leaderboard",
		nil,
	)

	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusUnauthorized,
			rec.Code,
		)
	}

	if adminCalled {
		t.Fatal(
			"admin middleware should not run when auth blocks request",
		)
	}
}

func TestRegisterRoutes_ReputationLeaderboard_AdminCanBlock(t *testing.T) {
	handler := newAdminRoutesTestHandler()

	authCalled := false

	adminMiddleware := func(
		next http.Handler,
	) http.Handler {
		return http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				http.Error(
					w,
					"forbidden",
					http.StatusForbidden,
				)
			},
		)
	}

	router := chi.NewRouter()

	RegisterRoutes(
		router,
		handler,
		testAuthMiddleware(&authCalled),
		adminMiddleware,
	)

	req := httptest.NewRequest(
		http.MethodGet,
		"/admin/reputation/leaderboard",
		nil,
	)

	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusForbidden,
			rec.Code,
		)
	}

	if !authCalled {
		t.Fatal(
			"expected auth middleware to run before admin middleware",
		)
	}
}

func TestRegisterRoutes_SuspendUser_Success(t *testing.T) {
	userService := &mockUserService{
		suspendFn: func(
			ctx context.Context,
			userID uint,
			adminID uint,
			reason string,
		) (*usersdomain.User, error) {
			if userID != 16 {
				t.Fatalf(
					"expected user ID 16, got %d",
					userID,
				)
			}

			if adminID != 14 {
				t.Fatalf(
					"expected admin ID 14, got %d",
					adminID,
				)
			}

			if reason != "Repeated no-shows" {
				t.Fatalf(
					"unexpected reason %q",
					reason,
				)
			}

			return &usersdomain.User{
				ID:               16,
				AccountStatus:    "suspended",
				SuspensionReason: reason,
			}, nil
		},
	}

	service := NewService(
		&mockReputationService{},
		userService,
		&mockJobService{},
	)
	handler := NewHandler(service)

	authCalled := false
	adminCalled := false

	router := chi.NewRouter()

	RegisterRoutes(
		router,
		handler,
		testAdminIdentityMiddleware(
			14,
			&authCalled,
		),
		testAdminOnlyMiddleware(&adminCalled),
	)

	req := httptest.NewRequest(
		http.MethodPost,
		"/admin/users/16/suspend",
		bytes.NewBufferString(
			`{"reason":"Repeated no-shows"}`,
		),
	)

	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusOK,
			rec.Code,
			rec.Body.String(),
		)
	}

	if !authCalled {
		t.Fatal(
			"expected auth middleware to be called",
		)
	}

	if !adminCalled {
		t.Fatal(
			"expected admin-only middleware to be called",
		)
	}
}

func TestRegisterRoutes_SuspendUser_MethodNotAllowed(t *testing.T) {
	handler := newAdminRoutesTestHandler()

	authCalled := false
	adminCalled := false

	router := chi.NewRouter()

	RegisterRoutes(
		router,
		handler,
		testAdminIdentityMiddleware(
			14,
			&authCalled,
		),
		testAdminOnlyMiddleware(&adminCalled),
	)

	req := httptest.NewRequest(
		http.MethodGet,
		"/admin/users/16/suspend",
		nil,
	)

	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusMethodNotAllowed,
			rec.Code,
		)
	}
}

func TestRegisterRoutes_SuspendUser_AuthCanBlock(t *testing.T) {
	handler := newAdminRoutesTestHandler()

	authMiddleware := func(
		next http.Handler,
	) http.Handler {
		return http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				http.Error(
					w,
					"unauthorized",
					http.StatusUnauthorized,
				)
			},
		)
	}

	adminCalled := false

	router := chi.NewRouter()

	RegisterRoutes(
		router,
		handler,
		authMiddleware,
		testAdminOnlyMiddleware(&adminCalled),
	)

	req := httptest.NewRequest(
		http.MethodPost,
		"/admin/users/16/suspend",
		bytes.NewBufferString(
			`{"reason":"Repeated no-shows"}`,
		),
	)

	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusUnauthorized,
			rec.Code,
		)
	}

	if adminCalled {
		t.Fatal(
			"admin middleware should not run when auth blocks request",
		)
	}
}

func TestRegisterRoutes_SuspendUser_AdminCanBlock(t *testing.T) {
	handler := newAdminRoutesTestHandler()

	authCalled := false

	adminMiddleware := func(
		next http.Handler,
	) http.Handler {
		return http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				http.Error(
					w,
					"forbidden",
					http.StatusForbidden,
				)
			},
		)
	}

	router := chi.NewRouter()

	RegisterRoutes(
		router,
		handler,
		testAdminIdentityMiddleware(
			14,
			&authCalled,
		),
		adminMiddleware,
	)

	req := httptest.NewRequest(
		http.MethodPost,
		"/admin/users/16/suspend",
		bytes.NewBufferString(
			`{"reason":"Repeated no-shows"}`,
		),
	)

	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusForbidden,
			rec.Code,
		)
	}

	if !authCalled {
		t.Fatal(
			"expected auth middleware to run before admin middleware",
		)
	}
}

func TestRegisterRoutes_ReactivateUser_Success(t *testing.T) {
	userService := &mockUserService{
		reactivateFn: func(
			ctx context.Context,
			userID uint, adminID uint,
		) (*usersdomain.User, error) {
			if userID != 16 {
				t.Fatalf(
					"expected user ID 16, got %d",
					userID,
				)
			}

			return &usersdomain.User{
				ID:            16,
				AccountStatus: "active",
			}, nil
		},
	}

	service := NewService(
		&mockReputationService{},
		userService,
		&mockJobService{},
	)
	handler := NewHandler(service)

	authCalled := false
	adminCalled := false

	router := chi.NewRouter()

	RegisterRoutes(
		router,
		handler,
		testAuthMiddleware(&authCalled),
		testAdminOnlyMiddleware(&adminCalled),
	)

	req := httptest.NewRequest(
		http.MethodPatch,
		"/admin/users/16/reactivate",
		nil,
	)

	req = requestWithAdminIdentity(req, 14)

	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusOK,
			rec.Code,
			rec.Body.String(),
		)
	}

	if !authCalled {
		t.Fatal(
			"expected auth middleware to be called",
		)
	}

	if !adminCalled {
		t.Fatal(
			"expected admin-only middleware to be called",
		)
	}
}

func TestRegisterRoutes_ReactivateUser_MethodNotAllowed(t *testing.T) {
	handler := newAdminRoutesTestHandler()

	authCalled := false
	adminCalled := false

	router := chi.NewRouter()

	RegisterRoutes(
		router,
		handler,
		testAuthMiddleware(&authCalled),
		testAdminOnlyMiddleware(&adminCalled),
	)

	req := httptest.NewRequest(
		http.MethodPost,
		"/admin/users/16/reactivate",
		nil,
	)

	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusMethodNotAllowed,
			rec.Code,
		)
	}
}

func TestRegisterRoutes_ReactivateUser_AuthCanBlock(t *testing.T) {
	handler := newAdminRoutesTestHandler()

	authMiddleware := func(
		next http.Handler,
	) http.Handler {
		return http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				http.Error(
					w,
					"unauthorized",
					http.StatusUnauthorized,
				)
			},
		)
	}

	adminCalled := false

	router := chi.NewRouter()

	RegisterRoutes(
		router,
		handler,
		authMiddleware,
		testAdminOnlyMiddleware(&adminCalled),
	)

	req := httptest.NewRequest(
		http.MethodPatch,
		"/admin/users/16/reactivate",
		nil,
	)

	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusUnauthorized,
			rec.Code,
		)
	}

	if adminCalled {
		t.Fatal(
			"admin middleware should not run when auth blocks request",
		)
	}
}

func TestRegisterRoutes_ReactivateUser_AdminCanBlock(t *testing.T) {
	handler := newAdminRoutesTestHandler()

	authCalled := false

	adminMiddleware := func(
		next http.Handler,
	) http.Handler {
		return http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				http.Error(
					w,
					"forbidden",
					http.StatusForbidden,
				)
			},
		)
	}

	router := chi.NewRouter()

	RegisterRoutes(
		router,
		handler,
		testAuthMiddleware(&authCalled),
		adminMiddleware,
	)

	req := httptest.NewRequest(
		http.MethodPatch,
		"/admin/users/16/reactivate",
		nil,
	)

	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusForbidden,
			rec.Code,
		)
	}

	if !authCalled {
		t.Fatal(
			"expected auth middleware to run before admin middleware",
		)
	}
}

func TestRegisterRoutes_ListUsers_Success(t *testing.T) {
	userService := &mockUserService{
		listForAdminFn: func(
			ctx context.Context,
			filters usersdomain.AdminUserFilters,
		) (*usersdomain.AdminUserListResponse, error) {
			if filters.Search != "Rodrigue" {
				t.Fatalf(
					"expected search Rodrigue, got %q",
					filters.Search,
				)
			}

			if filters.Role != "cleaner" {
				t.Fatalf(
					"expected role cleaner, got %q",
					filters.Role,
				)
			}

			if filters.AccountStatus != "active" {
				t.Fatalf(
					"expected account status active, got %q",
					filters.AccountStatus,
				)
			}

			if filters.Limit != 25 {
				t.Fatalf(
					"expected limit 25, got %d",
					filters.Limit,
				)
			}

			if filters.Offset != 10 {
				t.Fatalf(
					"expected offset 10, got %d",
					filters.Offset,
				)
			}

			return &usersdomain.AdminUserListResponse{
				Users: []usersdomain.User{
					{
						ID:            16,
						FullName:      "Rodrigue Ghenda",
						Email:         "rodrigue@test.com",
						Role:          "cleaner",
						AccountStatus: "active",
					},
				},
				Total:  1,
				Limit:  25,
				Offset: 10,
			}, nil
		},
	}

	service := NewService(
		&mockReputationService{},
		userService,
		&mockJobService{},
	)
	handler := NewHandler(service)

	authCalled := false
	adminCalled := false

	router := chi.NewRouter()

	RegisterRoutes(
		router,
		handler,
		testAuthMiddleware(&authCalled),
		testAdminOnlyMiddleware(&adminCalled),
	)

	req := httptest.NewRequest(
		http.MethodGet,
		"/admin/users?search=Rodrigue&role=cleaner&account_status=active&limit=25&offset=10",
		nil,
	)

	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusOK,
			rec.Code,
			rec.Body.String(),
		)
	}

	if !authCalled {
		t.Fatal("expected auth middleware to be called")
	}

	if !adminCalled {
		t.Fatal("expected admin-only middleware to be called")
	}
}

func TestRegisterRoutes_ListUsers_MethodNotAllowed(t *testing.T) {
	handler := newAdminRoutesTestHandler()

	authCalled := false
	adminCalled := false

	router := chi.NewRouter()

	RegisterRoutes(
		router,
		handler,
		testAuthMiddleware(&authCalled),
		testAdminOnlyMiddleware(&adminCalled),
	)

	req := httptest.NewRequest(
		http.MethodPost,
		"/admin/users",
		nil,
	)

	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusMethodNotAllowed,
			rec.Code,
		)
	}
}

func TestRegisterRoutes_ListUsers_AuthCanBlock(t *testing.T) {
	handler := newAdminRoutesTestHandler()

	authMiddleware := func(next http.Handler) http.Handler {
		return http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				http.Error(
					w,
					"unauthorized",
					http.StatusUnauthorized,
				)
			},
		)
	}

	adminCalled := false

	router := chi.NewRouter()

	RegisterRoutes(
		router,
		handler,
		authMiddleware,
		testAdminOnlyMiddleware(&adminCalled),
	)

	req := httptest.NewRequest(
		http.MethodGet,
		"/admin/users",
		nil,
	)

	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusUnauthorized,
			rec.Code,
		)
	}

	if adminCalled {
		t.Fatal(
			"admin middleware should not run when auth blocks request",
		)
	}
}

func TestRegisterRoutes_ListUsers_AdminCanBlock(t *testing.T) {
	handler := newAdminRoutesTestHandler()

	authCalled := false

	adminMiddleware := func(next http.Handler) http.Handler {
		return http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				http.Error(
					w,
					"forbidden",
					http.StatusForbidden,
				)
			},
		)
	}

	router := chi.NewRouter()

	RegisterRoutes(
		router,
		handler,
		testAuthMiddleware(&authCalled),
		adminMiddleware,
	)

	req := httptest.NewRequest(
		http.MethodGet,
		"/admin/users",
		nil,
	)

	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusForbidden,
			rec.Code,
		)
	}

	if !authCalled {
		t.Fatal(
			"expected auth middleware to run before admin middleware",
		)
	}
}

func TestRegisterRoutes_ListJobs_Success(t *testing.T) {
	jobService := &mockJobService{
		listForAdminFn: func(
			ctx context.Context,
			filters jobsdomain.AdminJobFilters,
		) (*jobsdomain.AdminJobListResponse, error) {
			if filters.Search != "Cleaner" {
				t.Fatalf(
					"expected search Cleaner, got %q",
					filters.Search,
				)
			}

			if filters.Status != "paused" {
				t.Fatalf(
					"expected status paused, got %q",
					filters.Status,
				)
			}

			if filters.JobType != "domestic" {
				t.Fatalf(
					"expected job type domestic, got %q",
					filters.JobType,
				)
			}

			if filters.ListingType != "shift" {
				t.Fatalf(
					"expected listing type shift, got %q",
					filters.ListingType,
				)
			}

			if filters.ClientID != 5 {
				t.Fatalf(
					"expected client ID 5, got %d",
					filters.ClientID,
				)
			}

			if filters.Limit != 25 {
				t.Fatalf(
					"expected limit 25, got %d",
					filters.Limit,
				)
			}

			if filters.Offset != 10 {
				t.Fatalf(
					"expected offset 10, got %d",
					filters.Offset,
				)
			}

			return &jobsdomain.AdminJobListResponse{
				Jobs: []jobsdomain.Job{
					{
						ID:          12,
						ClientID:    5,
						Title:       "Cleaner needed",
						Description: "Clean a flat",
						Location:    "London",
						JobType:     "domestic",
						ListingType: "shift",
						Budget:      150,
						Status:      "paused",
					},
				},
				Total:  1,
				Limit:  25,
				Offset: 10,
			}, nil
		},
	}

	service := NewService(
		&mockReputationService{},
		&mockUserService{},
		jobService,
	)
	handler := NewHandler(service)

	authCalled := false
	adminCalled := false

	router := chi.NewRouter()

	RegisterRoutes(
		router,
		handler,
		testAuthMiddleware(&authCalled),
		testAdminOnlyMiddleware(&adminCalled),
	)

	req := httptest.NewRequest(
		http.MethodGet,
		"/admin/jobs?search=Cleaner&status=paused&job_type=domestic&listing_type=shift&client_id=5&limit=25&offset=10",
		nil,
	)

	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusOK,
			rec.Code,
			rec.Body.String(),
		)
	}

	if !authCalled {
		t.Fatal("expected auth middleware to be called")
	}

	if !adminCalled {
		t.Fatal("expected admin-only middleware to be called")
	}
}

func TestRegisterRoutes_ListJobs_MethodNotAllowed(t *testing.T) {
	handler := newAdminRoutesTestHandler()

	authCalled := false
	adminCalled := false

	router := chi.NewRouter()

	RegisterRoutes(
		router,
		handler,
		testAuthMiddleware(&authCalled),
		testAdminOnlyMiddleware(&adminCalled),
	)

	req := httptest.NewRequest(
		http.MethodPost,
		"/admin/jobs",
		nil,
	)

	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusMethodNotAllowed,
			rec.Code,
		)
	}
}

func TestRegisterRoutes_ListJobs_AuthCanBlock(t *testing.T) {
	handler := newAdminRoutesTestHandler()

	authMiddleware := func(next http.Handler) http.Handler {
		return http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				http.Error(
					w,
					"unauthorized",
					http.StatusUnauthorized,
				)
			},
		)
	}

	adminCalled := false

	router := chi.NewRouter()

	RegisterRoutes(
		router,
		handler,
		authMiddleware,
		testAdminOnlyMiddleware(&adminCalled),
	)

	req := httptest.NewRequest(
		http.MethodGet,
		"/admin/jobs",
		nil,
	)

	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusUnauthorized,
			rec.Code,
		)
	}

	if adminCalled {
		t.Fatal(
			"admin middleware should not run when auth blocks request",
		)
	}
}

func TestRegisterRoutes_ListJobs_AdminCanBlock(t *testing.T) {
	handler := newAdminRoutesTestHandler()

	authCalled := false

	adminMiddleware := func(next http.Handler) http.Handler {
		return http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				http.Error(
					w,
					"forbidden",
					http.StatusForbidden,
				)
			},
		)
	}

	router := chi.NewRouter()

	RegisterRoutes(
		router,
		handler,
		testAuthMiddleware(&authCalled),
		adminMiddleware,
	)

	req := httptest.NewRequest(
		http.MethodGet,
		"/admin/jobs",
		nil,
	)

	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusForbidden,
			rec.Code,
		)
	}

	if !authCalled {
		t.Fatal(
			"expected auth middleware to run before admin middleware",
		)
	}
}
