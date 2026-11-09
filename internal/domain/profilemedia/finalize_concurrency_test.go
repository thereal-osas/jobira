package profilemedia

import (
	"context"
	"fmt"
	"sync"
	"testing"
)

type concurrentFinalizeRepository struct {
	Repository

	mu       sync.Mutex
	existing *ProfileMedia
}

func (r *concurrentFinalizeRepository) RegisterFinalizedMedia(
	ctx context.Context,
	media *ProfileMedia,
) (*ProfileMedia, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.existing != nil {
		return r.existing, false, nil
	}

	copy := *media
	copy.ID = 100

	r.existing = &copy

	return &copy, true, nil
}

type concurrentFinalizePromoter struct {
	mu sync.Mutex

	nextID int

	promotedKeys []string
	deletedKeys  []string
	pendingCalls int
}

func (p *concurrentFinalizePromoter) PromoteVersion(
	ctx context.Context,
	ownerType string,
	ownerID uint,
	pendingKey string,
	versionID string,
) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.nextID++

	key := fmt.Sprintf(
		"media/%s/%d/copy-%d.jpg",
		ownerType,
		ownerID,
		p.nextID,
	)

	p.promotedKeys = append(p.promotedKeys, key)

	return key, nil
}

func (p *concurrentFinalizePromoter) DeleteFinal(
	ctx context.Context,
	key string,
) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.deletedKeys = append(p.deletedKeys, key)

	return nil
}

func (p *concurrentFinalizePromoter) DeletePending(
	ctx context.Context,
	key string,
) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.pendingCalls++

	return nil
}

func TestFinalizationService_ConcurrentDuplicateSafety(t *testing.T) {
	repo := &concurrentFinalizeRepository{}
	promoter := &concurrentFinalizePromoter{}

	service := NewFinalizationService(
		repo,
		nil,
		promoter,
	)

	const workers = 10

	type result struct {
		media *ProfileMedia
		err   error
	}

	results := make(chan result, workers)

	var wg sync.WaitGroup
	start := make(chan struct{})

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			<-start

			media, err := service.finalize(
				context.Background(),
				"users",
				42,
				nil,
				finalizeTestRequest(),
				"version-123",
			)

			results <- result{
				media: media,
				err:   err,
			}
		}()
	}

	close(start)

	wg.Wait()
	close(results)

	for result := range results {
		if result.err != nil {
			t.Fatalf("finalisation failed: %v", result.err)
		}

		if result.media == nil {
			t.Fatal("expected registered media")
		}

		if result.media.ID != 100 {
			t.Fatalf(
				"expected registered ID 100, got %d",
				result.media.ID,
			)
		}
	}

	repo.mu.Lock()
	if repo.existing == nil {
		repo.mu.Unlock()
		t.Fatal("no media registered")
	}

	winningKey := repo.existing.StorageKey
	repo.mu.Unlock()

	promoter.mu.Lock()
	defer promoter.mu.Unlock()

	if len(promoter.promotedKeys) != workers {
		t.Fatalf(
			"expected %d promoted objects, got %d",
			workers,
			len(promoter.promotedKeys),
		)
	}

	if len(promoter.deletedKeys) != workers-1 {
		t.Fatalf(
			"expected %d redundant objects deleted, got %d",
			workers-1,
			len(promoter.deletedKeys),
		)
	}

	for _, deletedKey := range promoter.deletedKeys {
		if deletedKey == winningKey {
			t.Fatalf(
				"winning object was deleted: %s",
				winningKey,
			)
		}
	}

	if promoter.pendingCalls != 1 {
		t.Fatalf(
			"expected one pending cleanup, got %d",
			promoter.pendingCalls,
		)
	}
}
