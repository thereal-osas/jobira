package jobs

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rodrigueghenda/jobira/internal/security/identity"
)

func duplicateTestUser() identity.UserIdentity {
	return identity.UserIdentity{
		UserID: 5,
		Email:  "client@example.com",
		Role:   "client",
	}
}

func duplicateSourceJob(id uint, clientID uint) *Job {
	return &Job{
		ID:          id,
		ClientID:    clientID,
		Title:       "Office cleaner",
		Description: "Weekly office cleaning",
		Location:    "London",
		JobPurpose:  "commercial_cleaning",
		JobType:     "commercial",
		ListingType: "shift",
		Budget:      100,
		Status:      StatusOpen,
	}
}

func duplicateHandlerRequest(sourceID string, key string) *http.Request {
	req := authenticatedRequestWithURLParam(
		http.MethodPost,
		"/jobs/"+sourceID+"/duplicate",
		"",
		"id",
		sourceID,
		duplicateTestUser(),
	)

	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}

	return req
}

func TestHandlerDuplicateCreated(t *testing.T) {
	creates := 0

	repo := &MockRepository{
		GetByIDFunc: func(ctx context.Context, id uint) (*Job, error) {
			return duplicateSourceJob(id, 5), nil
		},
		CreateFunc: func(ctx context.Context, job *Job) error {
			creates++
			job.ID = 101
			return nil
		},
	}

	handler := NewHandler(NewService(repo, nil, nil))

	rec := httptest.NewRecorder()
	handler.Duplicate(rec, duplicateHandlerRequest("10", ""))

	if rec.Code != http.StatusCreated {
		t.Fatalf(
			"expected 201, got %d: %s",
			rec.Code,
			rec.Body.String(),
		)
	}

	if creates != 1 {
		t.Fatalf("expected one creation, got %d", creates)
	}

	var result Job
	if err := json.NewDecoder(rec.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}

	if result.ID != 101 {
		t.Fatalf("expected job ID 101, got %d", result.ID)
	}

	if result.RepostedFromJobID == nil ||
		*result.RepostedFromJobID != 10 {
		t.Fatal("expected repost source ID 10")
	}
}

func TestHandlerDuplicateIdempotencyRetry(t *testing.T) {
	repo := newIdempotencyTestRepository()

	repo.MockRepository.GetByIDFunc = func(
		ctx context.Context,
		id uint,
	) (*Job, error) {
		return duplicateSourceJob(id, 5), nil
	}

	handler := NewHandler(NewService(repo, nil, nil))

	first := httptest.NewRecorder()
	handler.Duplicate(
		first,
		duplicateHandlerRequest("10", "duplicate-retry-001"),
	)

	if first.Code != http.StatusCreated {
		t.Fatalf(
			"first request: expected 201, got %d: %s",
			first.Code,
			first.Body.String(),
		)
	}

	second := httptest.NewRecorder()
	handler.Duplicate(
		second,
		duplicateHandlerRequest("10", "duplicate-retry-001"),
	)

	if second.Code != http.StatusCreated {
		t.Fatalf(
			"retry: expected 201, got %d: %s",
			second.Code,
			second.Body.String(),
		)
	}

	if repo.creates != 1 {
		t.Fatalf(
			"expected one job creation, got %d",
			repo.creates,
		)
	}
}

func TestHandlerDuplicateIdempotencyConflict(t *testing.T) {
	repo := newIdempotencyTestRepository()

	repo.MockRepository.GetByIDFunc = func(
		ctx context.Context,
		id uint,
	) (*Job, error) {
		return duplicateSourceJob(id, 5), nil
	}

	handler := NewHandler(NewService(repo, nil, nil))

	first := httptest.NewRecorder()
	handler.Duplicate(
		first,
		duplicateHandlerRequest("10", "duplicate-conflict-001"),
	)

	if first.Code != http.StatusCreated {
		t.Fatalf(
			"first request: expected 201, got %d: %s",
			first.Code,
			first.Body.String(),
		)
	}

	// Reuse the same key for a different source job.
	second := httptest.NewRecorder()
	handler.Duplicate(
		second,
		duplicateHandlerRequest("20", "duplicate-conflict-001"),
	)

	if second.Code != http.StatusConflict {
		t.Fatalf(
			"expected 409, got %d: %s",
			second.Code,
			second.Body.String(),
		)
	}

	if repo.creates != 1 {
		t.Fatalf(
			"expected one creation, got %d",
			repo.creates,
		)
	}
}

func TestHandlerDuplicateForbidden(t *testing.T) {
	repo := &MockRepository{
		GetByIDFunc: func(ctx context.Context, id uint) (*Job, error) {
			return duplicateSourceJob(id, 99), nil
		},
	}

	handler := NewHandler(NewService(repo, nil, nil))

	rec := httptest.NewRecorder()
	handler.Duplicate(rec, duplicateHandlerRequest("10", ""))

	if rec.Code != http.StatusForbidden {
		t.Fatalf(
			"expected 403, got %d: %s",
			rec.Code,
			rec.Body.String(),
		)
	}
}

func TestHandlerDuplicateNotFound(t *testing.T) {
	repo := &MockRepository{
		GetByIDFunc: func(ctx context.Context, id uint) (*Job, error) {
			return nil, ErrJobNotFound
		},
	}

	handler := NewHandler(NewService(repo, nil, nil))

	rec := httptest.NewRecorder()
	handler.Duplicate(rec, duplicateHandlerRequest("999", ""))

	if rec.Code != http.StatusNotFound {
		t.Fatalf(
			"expected 404, got %d: %s",
			rec.Code,
			rec.Body.String(),
		)
	}
}
