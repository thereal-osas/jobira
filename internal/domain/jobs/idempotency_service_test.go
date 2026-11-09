package jobs

import (
	"context"
	"errors"
	"testing"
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
