package admin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	jobsdomain "github.com/rodrigueghenda/jobira/internal/domain/jobs"
	reputationdomain "github.com/rodrigueghenda/jobira/internal/domain/reputation"
	usersdomain "github.com/rodrigueghenda/jobira/internal/domain/users"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
)

func newAdminTestService(
	reputationService ReputationService,
	userService UserService,
) *Service {
	return NewService(
		reputationService,
		userService,
		&mockJobService{},
	)
}

func requestWithUserIDParam(
	method string,
	target string,
	userID string,
	body *bytes.Buffer,
) *http.Request {
	req := httptest.NewRequest(
		method,
		target,
		body,
	)

	routeContext := chi.NewRouteContext()
	routeContext.URLParams.Add("userID", userID)

	ctx := context.WithValue(
		req.Context(),
		chi.RouteCtxKey,
		routeContext,
	)

	return req.WithContext(ctx)
}

func requestWithAdminIdentity(
	req *http.Request,
	adminID uint,
) *http.Request {
	ctx := identity.WithUser(
		req.Context(),
		identity.UserIdentity{
			UserID: adminID,
			Role:   "admin",
		},
	)

	return req.WithContext(ctx)
}

func TestNewHandler(t *testing.T) {
	service := newAdminTestService(
		&mockReputationService{},
		&mockUserService{},
	)

	handler := NewHandler(service)

	if handler == nil {
		t.Fatal("expected handler")
	}

	if handler.service != service {
		t.Fatal("expected service assigned")
	}
}

func TestHandler_Dashboard_Success(t *testing.T) {
	service := newAdminTestService(
		&mockReputationService{},
		&mockUserService{},
	)
	handler := NewHandler(service)

	req := httptest.NewRequest(
		http.MethodGet,
		"/admin/dashboard",
		nil,
	)

	rec := httptest.NewRecorder()

	handler.Dashboard(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusOK,
			rec.Code,
		)
	}

	var responseBody DashboardMessage

	err := json.NewDecoder(rec.Body).Decode(
		&responseBody,
	)
	if err != nil {
		t.Fatalf(
			"failed to decode response: %v",
			err,
		)
	}

	if responseBody.Message != "Admin dashboard ready" {
		t.Fatalf(
			"expected dashboard message %q, got %q",
			"Admin dashboard ready",
			responseBody.Message,
		)
	}
}

func TestHandler_Dashboard_ContentType(t *testing.T) {
	service := newAdminTestService(
		&mockReputationService{},
		&mockUserService{},
	)
	handler := NewHandler(service)

	req := httptest.NewRequest(
		http.MethodGet,
		"/admin/dashboard",
		nil,
	)

	rec := httptest.NewRecorder()

	handler.Dashboard(rec, req)

	contentType := rec.Header().Get(
		"Content-Type",
	)

	if contentType != "application/json" {
		t.Fatalf(
			"expected application/json content type, got %q",
			contentType,
		)
	}
}

func TestHandler_ReputationLeaderboard_Success(t *testing.T) {
	verified := true

	reputationService := &mockReputationService{
		listLeaderboardFn: func(
			ctx context.Context,
			filters reputationdomain.LeaderboardFilters,
		) (*reputationdomain.LeaderboardResponse, error) {
			if filters.Search != "Rodrigue" {
				t.Fatalf(
					"expected search Rodrigue, got %q",
					filters.Search,
				)
			}

			if filters.Location != "London" {
				t.Fatalf(
					"expected location London, got %q",
					filters.Location,
				)
			}

			if filters.Verified == nil {
				t.Fatal("expected verified filter")
			}

			if *filters.Verified != verified {
				t.Fatalf(
					"expected verified true, got %t",
					*filters.Verified,
				)
			}

			if filters.SortBy != "reliability" {
				t.Fatalf(
					"expected sort_by reliability, got %q",
					filters.SortBy,
				)
			}

			if filters.SortOrder != "desc" {
				t.Fatalf(
					"expected sort_order desc, got %q",
					filters.SortOrder,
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

			return &reputationdomain.LeaderboardResponse{
				Items: []reputationdomain.LeaderboardEntry{
					{
						Rank:             1,
						CleanerID:        7,
						FullName:         "Rodrigue Cleaner",
						Location:         "London",
						ReliabilityScore: 95,
					},
				},
				Total:  1,
				Limit:  25,
				Offset: 10,
			}, nil
		},
	}

	service := newAdminTestService(
		reputationService,
		&mockUserService{},
	)
	handler := NewHandler(service)

	req := httptest.NewRequest(
		http.MethodGet,
		"/admin/reputation/leaderboard?search=Rodrigue&location=London&verified=true&sort_by=reliability&sort_order=desc&limit=25&offset=10",
		nil,
	)

	rec := httptest.NewRecorder()

	handler.ReputationLeaderboard(
		rec,
		req,
	)

	if rec.Code != http.StatusOK {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusOK,
			rec.Code,
			rec.Body.String(),
		)
	}

	var responseBody reputationdomain.LeaderboardResponse

	if err := json.NewDecoder(rec.Body).Decode(
		&responseBody,
	); err != nil {
		t.Fatalf(
			"failed to decode response: %v",
			err,
		)
	}

	if responseBody.Total != 1 {
		t.Fatalf(
			"expected total 1, got %d",
			responseBody.Total,
		)
	}

	if len(responseBody.Items) != 1 {
		t.Fatalf(
			"expected 1 leaderboard item, got %d",
			len(responseBody.Items),
		)
	}

	if responseBody.Items[0].CleanerID != 7 {
		t.Fatalf(
			"expected cleaner ID 7, got %d",
			responseBody.Items[0].CleanerID,
		)
	}

	if responseBody.Items[0].Rank != 1 {
		t.Fatalf(
			"expected rank 1, got %d",
			responseBody.Items[0].Rank,
		)
	}
}

func TestHandler_ReputationLeaderboard_NoOptionalFilters(t *testing.T) {
	reputationService := &mockReputationService{
		listLeaderboardFn: func(
			ctx context.Context,
			filters reputationdomain.LeaderboardFilters,
		) (*reputationdomain.LeaderboardResponse, error) {
			if filters.Verified != nil {
				t.Fatal("expected verified filter to be nil")
			}

			if filters.Limit != 0 {
				t.Fatalf(
					"expected raw limit 0, got %d",
					filters.Limit,
				)
			}

			if filters.Offset != 0 {
				t.Fatalf(
					"expected raw offset 0, got %d",
					filters.Offset,
				)
			}

			return &reputationdomain.LeaderboardResponse{
				Items:  []reputationdomain.LeaderboardEntry{},
				Total:  0,
				Limit:  50,
				Offset: 0,
			}, nil
		},
	}

	service := newAdminTestService(
		reputationService,
		&mockUserService{},
	)
	handler := NewHandler(service)

	req := httptest.NewRequest(
		http.MethodGet,
		"/admin/reputation/leaderboard",
		nil,
	)

	rec := httptest.NewRecorder()

	handler.ReputationLeaderboard(
		rec,
		req,
	)

	if rec.Code != http.StatusOK {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusOK,
			rec.Code,
			rec.Body.String(),
		)
	}
}

func TestHandler_ReputationLeaderboard_InvalidVerified(t *testing.T) {
	service := newAdminTestService(
		&mockReputationService{},
		&mockUserService{},
	)
	handler := NewHandler(service)

	req := httptest.NewRequest(
		http.MethodGet,
		"/admin/reputation/leaderboard?verified=maybe",
		nil,
	)

	rec := httptest.NewRecorder()

	handler.ReputationLeaderboard(
		rec,
		req,
	)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusBadRequest,
			rec.Code,
		)
	}
}

func TestHandler_ReputationLeaderboard_InvalidLimit(t *testing.T) {
	service := newAdminTestService(
		&mockReputationService{},
		&mockUserService{},
	)
	handler := NewHandler(service)

	req := httptest.NewRequest(
		http.MethodGet,
		"/admin/reputation/leaderboard?limit=abc",
		nil,
	)

	rec := httptest.NewRecorder()

	handler.ReputationLeaderboard(
		rec,
		req,
	)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusBadRequest,
			rec.Code,
		)
	}
}

func TestHandler_ReputationLeaderboard_InvalidOffset(t *testing.T) {
	service := newAdminTestService(
		&mockReputationService{},
		&mockUserService{},
	)
	handler := NewHandler(service)

	req := httptest.NewRequest(
		http.MethodGet,
		"/admin/reputation/leaderboard?offset=abc",
		nil,
	)

	rec := httptest.NewRecorder()

	handler.ReputationLeaderboard(
		rec,
		req,
	)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusBadRequest,
			rec.Code,
		)
	}
}

func TestHandler_ReputationLeaderboard_ServiceError(t *testing.T) {
	expectedErr := errors.New(
		"leaderboard unavailable",
	)

	reputationService := &mockReputationService{
		listLeaderboardFn: func(
			ctx context.Context,
			filters reputationdomain.LeaderboardFilters,
		) (*reputationdomain.LeaderboardResponse, error) {
			return nil, expectedErr
		},
	}

	service := newAdminTestService(
		reputationService,
		&mockUserService{},
	)
	handler := NewHandler(service)

	req := httptest.NewRequest(
		http.MethodGet,
		"/admin/reputation/leaderboard",
		nil,
	)

	rec := httptest.NewRecorder()

	handler.ReputationLeaderboard(
		rec,
		req,
	)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusInternalServerError,
			rec.Code,
		)
	}
}

func TestHandler_SuspendUser_Success(t *testing.T) {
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
				FullName:         "Test Cleaner",
				Email:            "cleaner@test.com",
				Role:             "user",
				AccountStatus:    "suspended",
				SuspensionReason: reason,
			}, nil
		},
	}

	service := newAdminTestService(
		&mockReputationService{},
		userService,
	)
	handler := NewHandler(service)

	body := bytes.NewBufferString(
		`{"reason":"Repeated no-shows"}`,
	)

	req := requestWithUserIDParam(
		http.MethodPost,
		"/admin/users/16/suspend",
		"16",
		body,
	)
	req = requestWithAdminIdentity(req, 14)

	rec := httptest.NewRecorder()

	handler.SuspendUser(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusOK,
			rec.Code,
			rec.Body.String(),
		)
	}

	var responseBody usersdomain.User

	if err := json.NewDecoder(rec.Body).Decode(
		&responseBody,
	); err != nil {
		t.Fatalf(
			"failed to decode response: %v",
			err,
		)
	}

	if responseBody.ID != 16 {
		t.Fatalf(
			"expected user ID 16, got %d",
			responseBody.ID,
		)
	}

	if responseBody.AccountStatus != "suspended" {
		t.Fatalf(
			"expected suspended status, got %q",
			responseBody.AccountStatus,
		)
	}

	if responseBody.SuspensionReason != "Repeated no-shows" {
		t.Fatalf(
			"unexpected suspension reason %q",
			responseBody.SuspensionReason,
		)
	}
}

func TestHandler_SuspendUser_Unauthorized(t *testing.T) {
	service := newAdminTestService(
		&mockReputationService{},
		&mockUserService{},
	)
	handler := NewHandler(service)

	body := bytes.NewBufferString(
		`{"reason":"Repeated no-shows"}`,
	)

	req := requestWithUserIDParam(
		http.MethodPost,
		"/admin/users/16/suspend",
		"16",
		body,
	)

	rec := httptest.NewRecorder()

	handler.SuspendUser(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusUnauthorized,
			rec.Code,
		)
	}
}

func TestHandler_SuspendUser_InvalidUserID(t *testing.T) {
	service := newAdminTestService(
		&mockReputationService{},
		&mockUserService{},
	)
	handler := NewHandler(service)

	body := bytes.NewBufferString(
		`{"reason":"Repeated no-shows"}`,
	)

	req := requestWithUserIDParam(
		http.MethodPost,
		"/admin/users/invalid/suspend",
		"invalid",
		body,
	)
	req = requestWithAdminIdentity(req, 14)

	rec := httptest.NewRecorder()

	handler.SuspendUser(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusBadRequest,
			rec.Code,
		)
	}
}

func TestHandler_SuspendUser_ZeroUserID(t *testing.T) {
	service := newAdminTestService(
		&mockReputationService{},
		&mockUserService{},
	)
	handler := NewHandler(service)

	body := bytes.NewBufferString(
		`{"reason":"Repeated no-shows"}`,
	)

	req := requestWithUserIDParam(
		http.MethodPost,
		"/admin/users/0/suspend",
		"0",
		body,
	)
	req = requestWithAdminIdentity(req, 14)

	rec := httptest.NewRecorder()

	handler.SuspendUser(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusBadRequest,
			rec.Code,
		)
	}
}

func TestHandler_SuspendUser_InvalidBody(t *testing.T) {
	service := newAdminTestService(
		&mockReputationService{},
		&mockUserService{},
	)
	handler := NewHandler(service)

	body := bytes.NewBufferString(`{`)

	req := requestWithUserIDParam(
		http.MethodPost,
		"/admin/users/16/suspend",
		"16",
		body,
	)
	req = requestWithAdminIdentity(req, 14)

	rec := httptest.NewRecorder()

	handler.SuspendUser(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusBadRequest,
			rec.Code,
		)
	}
}

func TestHandler_SuspendUser_ReasonRequired(t *testing.T) {
	userService := &mockUserService{
		suspendFn: func(
			ctx context.Context,
			userID uint,
			adminID uint,
			reason string,
		) (*usersdomain.User, error) {
			return nil, usersdomain.ErrSuspensionReasonRequired
		},
	}

	service := newAdminTestService(
		&mockReputationService{},
		userService,
	)
	handler := NewHandler(service)

	body := bytes.NewBufferString(
		`{"reason":""}`,
	)

	req := requestWithUserIDParam(
		http.MethodPost,
		"/admin/users/16/suspend",
		"16",
		body,
	)
	req = requestWithAdminIdentity(req, 14)

	rec := httptest.NewRecorder()

	handler.SuspendUser(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusBadRequest,
			rec.Code,
		)
	}
}

func TestHandler_SuspendUser_NotFound(t *testing.T) {
	userService := &mockUserService{
		suspendFn: func(
			ctx context.Context,
			userID uint,
			adminID uint,
			reason string,
		) (*usersdomain.User, error) {
			return nil, usersdomain.ErrUserNotFound
		},
	}

	service := newAdminTestService(
		&mockReputationService{},
		userService,
	)
	handler := NewHandler(service)

	body := bytes.NewBufferString(
		`{"reason":"Repeated no-shows"}`,
	)

	req := requestWithUserIDParam(
		http.MethodPost,
		"/admin/users/999/suspend",
		"999",
		body,
	)
	req = requestWithAdminIdentity(req, 14)

	rec := httptest.NewRecorder()

	handler.SuspendUser(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusNotFound,
			rec.Code,
		)
	}
}

func TestHandler_SuspendUser_CannotSuspendSelf(t *testing.T) {
	userService := &mockUserService{
		suspendFn: func(
			ctx context.Context,
			userID uint,
			adminID uint,
			reason string,
		) (*usersdomain.User, error) {
			return nil, usersdomain.ErrCannotSuspendSelf
		},
	}

	service := newAdminTestService(
		&mockReputationService{},
		userService,
	)
	handler := NewHandler(service)

	body := bytes.NewBufferString(
		`{"reason":"test"}`,
	)

	req := requestWithUserIDParam(
		http.MethodPost,
		"/admin/users/14/suspend",
		"14",
		body,
	)
	req = requestWithAdminIdentity(req, 14)

	rec := httptest.NewRecorder()

	handler.SuspendUser(rec, req)

	if rec.Code != http.StatusConflict {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusConflict,
			rec.Code,
		)
	}
}

func TestHandler_SuspendUser_AlreadySuspended(t *testing.T) {
	userService := &mockUserService{
		suspendFn: func(
			ctx context.Context,
			userID uint,
			adminID uint,
			reason string,
		) (*usersdomain.User, error) {
			return nil, usersdomain.ErrUserAlreadySuspended
		},
	}

	service := newAdminTestService(
		&mockReputationService{},
		userService,
	)
	handler := NewHandler(service)

	body := bytes.NewBufferString(
		`{"reason":"Repeated no-shows"}`,
	)

	req := requestWithUserIDParam(
		http.MethodPost,
		"/admin/users/16/suspend",
		"16",
		body,
	)
	req = requestWithAdminIdentity(req, 14)

	rec := httptest.NewRecorder()

	handler.SuspendUser(rec, req)

	if rec.Code != http.StatusConflict {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusConflict,
			rec.Code,
		)
	}
}

func TestHandler_SuspendUser_ServiceError(t *testing.T) {
	expectedErr := errors.New("database unavailable")

	userService := &mockUserService{
		suspendFn: func(
			ctx context.Context,
			userID uint,
			adminID uint,
			reason string,
		) (*usersdomain.User, error) {
			return nil, expectedErr
		},
	}

	service := newAdminTestService(
		&mockReputationService{},
		userService,
	)
	handler := NewHandler(service)

	body := bytes.NewBufferString(
		`{"reason":"Repeated no-shows"}`,
	)

	req := requestWithUserIDParam(
		http.MethodPost,
		"/admin/users/16/suspend",
		"16",
		body,
	)
	req = requestWithAdminIdentity(req, 14)

	rec := httptest.NewRecorder()

	handler.SuspendUser(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusInternalServerError,
			rec.Code,
		)
	}
}

func TestHandler_ReactivateUser_Success(t *testing.T) {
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
				FullName:      "Test Cleaner",
				AccountStatus: "active",
			}, nil
		},
	}

	service := newAdminTestService(
		&mockReputationService{},
		userService,
	)
	handler := NewHandler(service)

	req := requestWithUserIDParam(
		http.MethodPatch,
		"/admin/users/16/reactivate",
		"16",
		bytes.NewBuffer(nil),
	)

	req = requestWithAdminIdentity(req, 14)

	rec := httptest.NewRecorder()

	handler.ReactivateUser(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusOK,
			rec.Code,
			rec.Body.String(),
		)
	}

	var responseBody usersdomain.User

	if err := json.NewDecoder(rec.Body).Decode(
		&responseBody,
	); err != nil {
		t.Fatalf(
			"failed to decode response: %v",
			err,
		)
	}

	if responseBody.ID != 16 {
		t.Fatalf(
			"expected user ID 16, got %d",
			responseBody.ID,
		)
	}

	if responseBody.AccountStatus != "active" {
		t.Fatalf(
			"expected active status, got %q",
			responseBody.AccountStatus,
		)
	}
}

func TestHandler_ReactivateUser_InvalidUserID(t *testing.T) {
	service := newAdminTestService(
		&mockReputationService{},
		&mockUserService{},
	)
	handler := NewHandler(service)

	req := requestWithUserIDParam(
		http.MethodPatch,
		"/admin/users/invalid/reactivate",
		"invalid",
		bytes.NewBuffer(nil),
	)

	rec := httptest.NewRecorder()

	handler.ReactivateUser(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusBadRequest,
			rec.Code,
		)
	}
}

func TestHandler_ReactivateUser_NotFound(t *testing.T) {
	userService := &mockUserService{
		reactivateFn: func(
			ctx context.Context,
			userID uint, adminID uint,
		) (*usersdomain.User, error) {
			return nil, usersdomain.ErrUserNotFound
		},
	}

	service := newAdminTestService(
		&mockReputationService{},
		userService,
	)
	handler := NewHandler(service)

	req := requestWithUserIDParam(
		http.MethodPatch,
		"/admin/users/999/reactivate",
		"999",
		bytes.NewBuffer(nil),
	)

	req = requestWithAdminIdentity(req, 14)

	rec := httptest.NewRecorder()

	handler.ReactivateUser(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusNotFound,
			rec.Code,
		)
	}
}

func TestHandler_ReactivateUser_AlreadyActive(t *testing.T) {
	userService := &mockUserService{
		reactivateFn: func(
			ctx context.Context,
			userID uint, adminID uint,
		) (*usersdomain.User, error) {
			return nil, usersdomain.ErrUserAlreadyActive
		},
	}

	service := newAdminTestService(
		&mockReputationService{},
		userService,
	)
	handler := NewHandler(service)

	req := requestWithUserIDParam(
		http.MethodPatch,
		"/admin/users/16/reactivate",
		"16",
		bytes.NewBuffer(nil),
	)

	req = requestWithAdminIdentity(req, 14)

	rec := httptest.NewRecorder()

	handler.ReactivateUser(rec, req)

	if rec.Code != http.StatusConflict {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusConflict,
			rec.Code,
		)
	}
}

func TestHandler_ReactivateUser_ServiceError(t *testing.T) {
	expectedErr := errors.New("database unavailable")

	userService := &mockUserService{
		reactivateFn: func(
			ctx context.Context,
			userID uint, adminID uint,
		) (*usersdomain.User, error) {
			return nil, expectedErr
		},
	}

	service := newAdminTestService(
		&mockReputationService{},
		userService,
	)
	handler := NewHandler(service)

	req := requestWithUserIDParam(
		http.MethodPatch,
		"/admin/users/16/reactivate",
		"16",
		bytes.NewBuffer(nil),
	)

	req = requestWithAdminIdentity(req, 14)

	rec := httptest.NewRecorder()

	handler.ReactivateUser(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusInternalServerError,
			rec.Code,
		)
	}
}

func TestHandler_ListUsers_Success(t *testing.T) {
	userService := &mockUserService{
		listForAdminFn: func(
			ctx context.Context,
			filters usersdomain.AdminUserFilters,
		) (*usersdomain.AdminUserListResponse, error) {
			if filters.Search != "Rodrigue" {
				t.Fatalf("expected search Rodrigue, got %q", filters.Search)
			}

			if filters.Role != "cleaner" {
				t.Fatalf("expected role cleaner, got %q", filters.Role)
			}

			if filters.AccountStatus != "active" {
				t.Fatalf(
					"expected account status active, got %q",
					filters.AccountStatus,
				)
			}

			if filters.Limit != 25 {
				t.Fatalf("expected limit 25, got %d", filters.Limit)
			}

			if filters.Offset != 10 {
				t.Fatalf("expected offset 10, got %d", filters.Offset)
			}

			return &usersdomain.AdminUserListResponse{
				Users: []usersdomain.User{
					{
						ID:            16,
						FullName:      "Rodrigue Cleaner",
						AccountStatus: "active",
					},
				},
				Total:  1,
				Limit:  25,
				Offset: 10,
			}, nil
		},
	}

	service := newAdminTestService(
		&mockReputationService{},
		userService,
	)
	handler := NewHandler(service)

	req := httptest.NewRequest(
		http.MethodGet,
		"/admin/users?search=Rodrigue&role=cleaner&account_status=active&limit=25&offset=10",
		nil,
	)

	rec := httptest.NewRecorder()

	handler.ListUsers(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusOK,
			rec.Code,
			rec.Body.String(),
		)
	}

	var responseBody usersdomain.AdminUserListResponse

	if err := json.NewDecoder(rec.Body).Decode(&responseBody); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if responseBody.Total != 1 {
		t.Fatalf("expected total 1, got %d", responseBody.Total)
	}

	if len(responseBody.Users) != 1 {
		t.Fatalf("expected 1 user, got %d", len(responseBody.Users))
	}

	if responseBody.Users[0].ID != 16 {
		t.Fatalf("expected user ID 16, got %d", responseBody.Users[0].ID)
	}
}

func TestHandler_ListUsers_InvalidLimit(t *testing.T) {
	service := newAdminTestService(
		&mockReputationService{},
		&mockUserService{},
	)
	handler := NewHandler(service)

	req := httptest.NewRequest(
		http.MethodGet,
		"/admin/users?limit=abc",
		nil,
	)

	rec := httptest.NewRecorder()

	handler.ListUsers(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusBadRequest,
			rec.Code,
		)
	}
}

func TestHandler_ListUsers_InvalidOffset(t *testing.T) {
	service := newAdminTestService(
		&mockReputationService{},
		&mockUserService{},
	)
	handler := NewHandler(service)

	req := httptest.NewRequest(
		http.MethodGet,
		"/admin/users?offset=abc",
		nil,
	)

	rec := httptest.NewRecorder()

	handler.ListUsers(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusBadRequest,
			rec.Code,
		)
	}
}

func TestHandler_ListUsers_InvalidFilters(t *testing.T) {
	userService := &mockUserService{
		listForAdminFn: func(
			ctx context.Context,
			filters usersdomain.AdminUserFilters,
		) (*usersdomain.AdminUserListResponse, error) {
			return nil, usersdomain.ErrInvalidInput
		},
	}

	service := newAdminTestService(
		&mockReputationService{},
		userService,
	)
	handler := NewHandler(service)

	req := httptest.NewRequest(
		http.MethodGet,
		"/admin/users?account_status=deleted",
		nil,
	)

	rec := httptest.NewRecorder()

	handler.ListUsers(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusBadRequest,
			rec.Code,
		)
	}
}

func TestHandler_ListUsers_ServiceError(t *testing.T) {
	expectedErr := errors.New("users unavailable")

	userService := &mockUserService{
		listForAdminFn: func(
			ctx context.Context,
			filters usersdomain.AdminUserFilters,
		) (*usersdomain.AdminUserListResponse, error) {
			return nil, expectedErr
		},
	}

	service := newAdminTestService(
		&mockReputationService{},
		userService,
	)
	handler := NewHandler(service)

	req := httptest.NewRequest(
		http.MethodGet,
		"/admin/users",
		nil,
	)

	rec := httptest.NewRecorder()

	handler.ListUsers(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusInternalServerError,
			rec.Code,
		)
	}
}

func TestHandler_ListJobs_Success(t *testing.T) {
	jobService := &mockJobService{
		listForAdminFn: func(
			ctx context.Context,
			filters jobsdomain.AdminJobFilters,
		) (*jobsdomain.AdminJobListResponse, error) {
			if filters.Search != "Cleaner" {
				t.Fatalf("expected search Cleaner, got %q", filters.Search)
			}

			if filters.Status != "paused" {
				t.Fatalf("expected status paused, got %q", filters.Status)
			}

			if filters.JobType != "domestic" {
				t.Fatalf("expected job type domestic, got %q", filters.JobType)
			}

			if filters.ListingType != "shift" {
				t.Fatalf(
					"expected listing type shift, got %q",
					filters.ListingType,
				)
			}

			if filters.ClientID != 5 {
				t.Fatalf("expected client ID 5, got %d", filters.ClientID)
			}

			if filters.Limit != 25 {
				t.Fatalf("expected limit 25, got %d", filters.Limit)
			}

			if filters.Offset != 10 {
				t.Fatalf("expected offset 10, got %d", filters.Offset)
			}

			return &jobsdomain.AdminJobListResponse{
				Jobs: []jobsdomain.Job{
					{
						ID:          12,
						ClientID:    5,
						Title:       "Cleaner needed",
						Status:      "paused",
						JobType:     "domestic",
						ListingType: "shift",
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

	req := httptest.NewRequest(
		http.MethodGet,
		"/admin/jobs?search=Cleaner&status=paused&job_type=domestic&listing_type=shift&client_id=5&limit=25&offset=10",
		nil,
	)

	rec := httptest.NewRecorder()

	handler.ListJobs(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusOK,
			rec.Code,
			rec.Body.String(),
		)
	}

	var responseBody jobsdomain.AdminJobListResponse

	if err := json.NewDecoder(rec.Body).Decode(&responseBody); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if responseBody.Total != 1 {
		t.Fatalf("expected total 1, got %d", responseBody.Total)
	}

	if len(responseBody.Jobs) != 1 {
		t.Fatalf("expected 1 job, got %d", len(responseBody.Jobs))
	}

	if responseBody.Jobs[0].ID != 12 {
		t.Fatalf("expected job ID 12, got %d", responseBody.Jobs[0].ID)
	}
}

func TestHandler_ListJobs_InvalidClientID(t *testing.T) {
	service := NewService(
		&mockReputationService{},
		&mockUserService{},
		&mockJobService{},
	)
	handler := NewHandler(service)

	req := httptest.NewRequest(
		http.MethodGet,
		"/admin/jobs?client_id=abc",
		nil,
	)

	rec := httptest.NewRecorder()

	handler.ListJobs(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusBadRequest,
			rec.Code,
		)
	}
}

func TestHandler_ListJobs_InvalidLimit(t *testing.T) {
	service := NewService(
		&mockReputationService{},
		&mockUserService{},
		&mockJobService{},
	)
	handler := NewHandler(service)

	req := httptest.NewRequest(
		http.MethodGet,
		"/admin/jobs?limit=abc",
		nil,
	)

	rec := httptest.NewRecorder()

	handler.ListJobs(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusBadRequest,
			rec.Code,
		)
	}
}

func TestHandler_ListJobs_InvalidOffset(t *testing.T) {
	service := NewService(
		&mockReputationService{},
		&mockUserService{},
		&mockJobService{},
	)
	handler := NewHandler(service)

	req := httptest.NewRequest(
		http.MethodGet,
		"/admin/jobs?offset=abc",
		nil,
	)

	rec := httptest.NewRecorder()

	handler.ListJobs(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusBadRequest,
			rec.Code,
		)
	}
}

func TestHandler_ListJobs_InvalidFilters(t *testing.T) {
	jobService := &mockJobService{
		listForAdminFn: func(
			ctx context.Context,
			filters jobsdomain.AdminJobFilters,
		) (*jobsdomain.AdminJobListResponse, error) {
			return nil, jobsdomain.ErrInvalidInput
		},
	}

	service := NewService(
		&mockReputationService{},
		&mockUserService{},
		jobService,
	)
	handler := NewHandler(service)

	req := httptest.NewRequest(
		http.MethodGet,
		"/admin/jobs?status=deleted",
		nil,
	)

	rec := httptest.NewRecorder()

	handler.ListJobs(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusBadRequest,
			rec.Code,
		)
	}
}

func TestHandler_ListJobs_ServiceError(t *testing.T) {
	expectedErr := errors.New("jobs unavailable")

	jobService := &mockJobService{
		listForAdminFn: func(
			ctx context.Context,
			filters jobsdomain.AdminJobFilters,
		) (*jobsdomain.AdminJobListResponse, error) {
			return nil, expectedErr
		},
	}

	service := NewService(
		&mockReputationService{},
		&mockUserService{},
		jobService,
	)
	handler := NewHandler(service)

	req := httptest.NewRequest(
		http.MethodGet,
		"/admin/jobs",
		nil,
	)

	rec := httptest.NewRecorder()

	handler.ListJobs(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusInternalServerError,
			rec.Code,
		)
	}
}
