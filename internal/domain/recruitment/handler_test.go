package recruitment

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
)

type recordingConfirmationRepository struct {
	outcome        *HiringOutcome
	err            error
	calls          int
	applicationID  uint
	companyID      uint
	actorUserID    uint
	employmentType EmploymentType
}

func (m *recordingConfirmationRepository) ConfirmAcceptedHireWithOutbox(
	ctx context.Context,
	applicationID uint,
	companyID uint,
	actorUserID uint,
	employmentType EmploymentType,
) (*HiringOutcome, error) {
	m.calls++
	m.applicationID = applicationID
	m.companyID = companyID
	m.actorUserID = actorUserID
	m.employmentType = employmentType

	if m.err != nil {
		return nil, m.err
	}
	return m.outcome, nil
}

func newConfirmationTestRouter(
	repository *recordingConfirmationRepository,
	user *identity.UserIdentity,
) http.Handler {
	service := NewHiringConfirmationService(repository, nil)
	handler := NewHandler(service)

	r := chi.NewRouter()

	r.Post(
		"/recruitment/applications/{applicationID}/confirm",
		func(w http.ResponseWriter, req *http.Request) {
			if user != nil {
				req = req.WithContext(
					identity.WithUser(req.Context(), *user),
				)
			}
			handler.ConfirmHire(w, req)
		},
	)

	return r
}

func sendConfirmationRequest(
	t *testing.T,
	router http.Handler,
	path string,
	body string,
) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(
		http.MethodPost,
		path,
		bytes.NewBufferString(body),
	)
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestHiringConfirmationHandlerSuccess(t *testing.T) {
	repository := &recordingConfirmationRepository{
		outcome: confirmedHiringOutcome(),
	}

	user := &identity.UserIdentity{
		UserID: 12,
		Role:   "company",
	}

	router := newConfirmationTestRouter(repository, user)

	rec := sendConfirmationRequest(
		t,
		router,
		"/recruitment/applications/25/confirm",
		`{"company_id":7,"employment_type":"full_time"}`,
	)

	if rec.Code != http.StatusCreated {
		t.Fatalf(
			"expected 201, got %d: %s",
			rec.Code,
			rec.Body.String(),
		)
	}

	var result ConfirmHireResult
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}

	if result.Outcome == nil || result.Outcome.ID != 101 {
		t.Fatalf("unexpected outcome: %+v", result.Outcome)
	}

	if !result.XPQueued {
		t.Fatal("expected XP to be queued")
	}

	if result.XPReconciled {
		t.Fatal("XP must not be reconciled synchronously")
	}

	if repository.calls != 1 {
		t.Fatalf("expected one repository call, got %d", repository.calls)
	}

	if repository.applicationID != 25 ||
		repository.companyID != 7 ||
		repository.actorUserID != 12 ||
		repository.employmentType != EmploymentFullTime {
		t.Fatalf("unexpected repository arguments: %+v", repository)
	}
}

func TestHiringConfirmationHandlerUnauthenticated(t *testing.T) {
	repository := &recordingConfirmationRepository{
		outcome: confirmedHiringOutcome(),
	}

	router := newConfirmationTestRouter(repository, nil)

	rec := sendConfirmationRequest(
		t,
		router,
		"/recruitment/applications/25/confirm",
		`{"company_id":7,"employment_type":"full_time"}`,
	)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}

	if repository.calls != 0 {
		t.Fatal("repository must not be called without authentication")
	}
}

func TestHiringConfirmationHandlerInvalidRequests(t *testing.T) {
	tests := []struct {
		name string
		path string
		body string
	}{
		{
			name: "invalid application ID",
			path: "/recruitment/applications/abc/confirm",
			body: `{"company_id":7,"employment_type":"full_time"}`,
		},
		{
			name: "zero application ID",
			path: "/recruitment/applications/0/confirm",
			body: `{"company_id":7,"employment_type":"full_time"}`,
		},
		{
			name: "missing company",
			path: "/recruitment/applications/25/confirm",
			body: `{"employment_type":"full_time"}`,
		},
		{
			name: "invalid employment type",
			path: "/recruitment/applications/25/confirm",
			body: `{"company_id":7,"employment_type":"temporary"}`,
		},
		{
			name: "malformed JSON",
			path: "/recruitment/applications/25/confirm",
			body: `{"company_id":`,
		},
		{
			name: "unknown field",
			path: "/recruitment/applications/25/confirm",
			body: `{"company_id":7,"employment_type":"full_time","extra":true}`,
		},
		{
			name: "multiple JSON objects",
			path: "/recruitment/applications/25/confirm",
			body: `{"company_id":7,"employment_type":"full_time"} {}`,
		},
		{
			name: "oversized body",
			path: "/recruitment/applications/25/confirm",
			body: `{"padding":"` + string(bytes.Repeat([]byte("x"), 5000)) + `"}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repository := &recordingConfirmationRepository{
				outcome: confirmedHiringOutcome(),
			}

			user := &identity.UserIdentity{UserID: 12}
			router := newConfirmationTestRouter(repository, user)

			rec := sendConfirmationRequest(t, router, tt.path, tt.body)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf(
					"expected 400, got %d: %s",
					rec.Code,
					rec.Body.String(),
				)
			}

			if repository.calls != 0 {
				t.Fatal("invalid request must not reach repository")
			}
		})
	}
}

func TestHiringConfirmationHandlerErrors(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want int
	}{
		{
			name: "invalid outcome",
			err:  ErrInvalidOutcome,
			want: http.StatusBadRequest,
		},
		{
			name: "duplicate or ineligible hire",
			err:  ErrHireNotConfirmable,
			want: http.StatusConflict,
		},
		{
			name: "forbidden",
			err:  ErrHiringForbidden,
			want: http.StatusForbidden,
		},
		{
			name: "company not found",
			err:  ErrCompanyNotFound,
			want: http.StatusNotFound,
		},
		{
			name: "service unavailable",
			err:  ErrConfirmationNotConfigured,
			want: http.StatusServiceUnavailable,
		},
		{
			name: "unexpected database error",
			err:  errors.New("database unavailable"),
			want: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repository := &recordingConfirmationRepository{
				err: tt.err,
			}

			user := &identity.UserIdentity{UserID: 12}
			router := newConfirmationTestRouter(repository, user)

			rec := sendConfirmationRequest(
				t,
				router,
				"/recruitment/applications/25/confirm",
				`{"company_id":7,"employment_type":"full_time"}`,
			)

			if rec.Code != tt.want {
				t.Fatalf(
					"expected %d, got %d: %s",
					tt.want,
					rec.Code,
					rec.Body.String(),
				)
			}

			if repository.calls != 1 {
				t.Fatalf("expected one repository call, got %d", repository.calls)
			}
		})
	}
}

func TestHiringConfirmationHandlerUsesAuthenticatedActor(t *testing.T) {
	repository := &recordingConfirmationRepository{
		outcome: confirmedHiringOutcome(),
	}

	user := &identity.UserIdentity{
		UserID: 12,
		Role:   "company",
	}

	router := newConfirmationTestRouter(repository, user)

	rec := sendConfirmationRequest(
		t,
		router,
		"/recruitment/applications/25/confirm",
		`{"company_id":7,"employment_type":"full_time","actor_user_id":999}`,
	)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected unknown actor field rejection, got %d", rec.Code)
	}

	if repository.calls != 0 {
		t.Fatal("client-supplied actor ID must not reach repository")
	}

	rec = sendConfirmationRequest(
		t,
		router,
		"/recruitment/applications/25/confirm",
		`{"company_id":7,"employment_type":"full_time"}`,
	)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}

	if repository.actorUserID != user.UserID {
		t.Fatalf(
			"expected authenticated actor %d, got %d",
			user.UserID,
			repository.actorUserID,
		)
	}
}
