package jobs

import (
	"context"
	"errors"
	"testing"

	"github.com/lib/pq"
)

type idempotencyTestRepository struct {
	*MockRepository

	jobsByKey map[string]*Job
	creates   int
	nextID    uint
}

func newIdempotencyTestRepository() *idempotencyTestRepository {
	return &idempotencyTestRepository{
		MockRepository: &MockRepository{},
		jobsByKey:      make(map[string]*Job),
		nextID:         100,
	}
}

func (r *idempotencyTestRepository) Create(
	ctx context.Context,
	job *Job,
) error {
	r.creates++
	r.nextID++
	job.ID = r.nextID

	if job.IdempotencyKey != nil {
		r.jobsByKey[*job.IdempotencyKey] = job
	}

	return nil
}

func (r *idempotencyTestRepository) GetByIdempotencyKey(
	ctx context.Context,
	clientID uint,
	key string,
) (*Job, error) {
	job, exists := r.jobsByKey[key]
	if !exists || job.ClientID != clientID {
		return nil, ErrJobNotFound
	}

	return job, nil
}

func testIdempotencyRequest(key string) CreateJobRequest {
	return CreateJobRequest{
		Title:          "Office cleaner",
		Description:    "Weekly office cleaning",
		Location:       "London",
		JobPurpose:     "commercial_cleaning",
		JobType:        "commercial",
		ListingType:    "shift",
		Budget:         100,
		IdempotencyKey: &key,
	}
}

func TestServiceCreateIdempotencyRetry(t *testing.T) {
	repo := newIdempotencyTestRepository()
	service := NewService(repo, nil, nil)

	req := testIdempotencyRequest("retry-001")

	first, err := service.Create(context.Background(), 5, req)
	if err != nil {
		t.Fatalf("first creation failed: %v", err)
	}

	second, err := service.Create(context.Background(), 5, req)
	if err != nil {
		t.Fatalf("retry failed: %v", err)
	}

	if first.ID != second.ID {
		t.Fatalf(
			"expected same job ID, got %d and %d",
			first.ID,
			second.ID,
		)
	}

	if repo.creates != 1 {
		t.Fatalf(
			"expected one creation, got %d",
			repo.creates,
		)
	}
}

func TestServiceCreateIdempotencyConflict(t *testing.T) {
	repo := newIdempotencyTestRepository()
	service := NewService(repo, nil, nil)

	req := testIdempotencyRequest("conflict-001")

	_, err := service.Create(context.Background(), 5, req)
	if err != nil {
		t.Fatalf("first creation failed: %v", err)
	}

	req.Budget = 250

	_, err = service.Create(context.Background(), 5, req)

	if !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf(
			"expected ErrIdempotencyConflict, got %v",
			err,
		)
	}

	if repo.creates != 1 {
		t.Fatalf(
			"expected one creation after conflict, got %d",
			repo.creates,
		)
	}
}

func TestServiceCreateIdempotencyAfterEdit(t *testing.T) {
	repo := newIdempotencyTestRepository()
	service := NewService(repo, nil, nil)

	req := testIdempotencyRequest("edited-001")

	first, err := service.Create(context.Background(), 5, req)
	if err != nil {
		t.Fatalf("first creation failed: %v", err)
	}

	// Simulate editing the persisted job.
	first.Title = "Updated office cleaner"
	first.Budget = 300

	second, err := service.Create(context.Background(), 5, req)
	if err != nil {
		t.Fatalf("retry after edit failed: %v", err)
	}

	if second.ID != first.ID {
		t.Fatal("retry should return the original job")
	}

	if repo.creates != 1 {
		t.Fatalf(
			"expected one creation, got %d",
			repo.creates,
		)
	}
}

func TestServiceCreateSameKeyDifferentClients(t *testing.T) {
	repo := newIdempotencyTestRepository()
	service := NewService(repo, nil, nil)

	req := testIdempotencyRequest("shared-key")

	first, err := service.Create(context.Background(), 5, req)
	if err != nil {
		t.Fatal(err)
	}

	second, err := service.Create(context.Background(), 6, req)
	if err != nil {
		t.Fatal(err)
	}

	if first.ID == second.ID {
		t.Fatal("different clients must create different jobs")
	}

	if repo.creates != 2 {
		t.Fatalf("expected two creations, got %d", repo.creates)
	}
}

type transactionalIdempotencyTestRepository struct {
	*idempotencyTestRepository
	existingJob *Job
}

func (r *transactionalIdempotencyTestRepository) CreateWithPostingUsage(
	ctx context.Context,
	job *Job,
	countDaily bool,
	countUsage bool,
) error {
	return &pq.Error{
		Code:       "23505",
		Constraint: "idx_jobs_client_idempotency",
	}
}

func (r *transactionalIdempotencyTestRepository) GetByIdempotencyKey(
	ctx context.Context,
	clientID uint,
	key string,
) (*Job, error) {
	if r.existingJob == nil {
		return nil, ErrJobNotFound
	}

	return r.existingJob, nil
}

func TestServiceCreateTransactionalIdempotencyConflict(t *testing.T) {
	key := "transaction-conflict-001"

	originalRequest := testIdempotencyRequest(key)

	originalHash, err := hashJobRequest(originalRequest)
	if err != nil {
		t.Fatal(err)
	}

	repo := &transactionalIdempotencyTestRepository{
		idempotencyTestRepository: newIdempotencyTestRepository(),
		existingJob: &Job{
			ID:                     101,
			ClientID:               5,
			IdempotencyKey:         &key,
			IdempotencyRequestHash: &originalHash,
		},
	}

	service := NewService(repo, nil, nil)

	// Reuse the same key with a different request.
	conflictingRequest := testIdempotencyRequest(key)
	conflictingRequest.Budget = 250

	job, err := service.Create(
		context.Background(),
		5,
		conflictingRequest,
	)

	if !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf(
			"expected ErrIdempotencyConflict, got %v",
			err,
		)
	}

	if job != nil {
		t.Fatalf("expected no job on conflict, got %+v", job)
	}
}
