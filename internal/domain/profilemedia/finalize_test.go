package profilemedia

import (
	"context"
	"errors"
	"testing"
)

type finalizeTestRepository struct {
	Repository

	result  *ProfileMedia
	created bool
	err     error
	calls   int
}

func (r *finalizeTestRepository) RegisterFinalizedMedia(
	ctx context.Context,
	media *ProfileMedia,
) (*ProfileMedia, bool, error) {
	r.calls++

	if r.err != nil {
		return nil, false, r.err
	}
	if r.result != nil {
		return r.result, r.created, nil
	}
	return media, true, nil
}

type finalizeTestPromoter struct {
	finalKey       string
	promoteErr     error
	deleteFinalErr error

	promoteCalls       int
	deleteFinalCalls   int
	deletePendingCalls int
	deletedFinalKey    string
	deletedPendingKey  string
}

func (p *finalizeTestPromoter) PromoteVersion(
	ctx context.Context,
	ownerType string,
	ownerID uint,
	pendingKey string,
	versionID string,
) (string, error) {
	p.promoteCalls++

	if p.promoteErr != nil {
		return "", p.promoteErr
	}
	return p.finalKey, nil
}

func (p *finalizeTestPromoter) DeleteFinal(
	ctx context.Context,
	finalKey string,
) error {
	p.deleteFinalCalls++
	p.deletedFinalKey = finalKey
	return p.deleteFinalErr
}

func (p *finalizeTestPromoter) DeletePending(
	ctx context.Context,
	pendingKey string,
) error {
	p.deletePendingCalls++
	p.deletedPendingKey = pendingKey
	return nil
}

func finalizeTestRequest() FinalizeMediaRequest {
	return FinalizeMediaRequest{
		ObjectKey: "pending/users/42/photo.jpg",
		MediaType: MediaTypePortfolio,
		Caption:   "Kitchen",
		SortOrder: 0,
	}
}

func TestFinalizationService_NewUpload(t *testing.T) {
	repo := &finalizeTestRepository{
		created: true,
	}
	promoter := &finalizeTestPromoter{
		finalKey: "media/users/42/new.jpg",
	}

	service := NewFinalizationService(repo, nil, promoter)

	result, err := service.finalize(
		context.Background(),
		"users",
		42,
		nil,
		finalizeTestRequest(),
		"version-123",
	)
	if err != nil {
		t.Fatal(err)
	}
	if result == nil {
		t.Fatal("expected registered media")
	}
	if repo.calls != 1 {
		t.Fatalf("expected 1 registration, got %d", repo.calls)
	}
	if promoter.deleteFinalCalls != 0 {
		t.Fatal("newly registered image must not be deleted")
	}
	if promoter.deletePendingCalls != 1 {
		t.Fatal("pending upload should be cleaned up after registration")
	}
}

func TestFinalizationService_DuplicateDeletesOnlyNewCopy(t *testing.T) {
	ownerID := uint(42)

	existing := &ProfileMedia{
		ID:              25,
		OwnerUserID:     &ownerID,
		MediaType:       MediaTypePortfolio,
		StorageKey:      "media/users/42/original.jpg",
		SourceUploadKey: "pending/users/42/photo.jpg",
	}

	repo := &finalizeTestRepository{
		result:  existing,
		created: false,
	}
	promoter := &finalizeTestPromoter{
		finalKey: "media/users/42/redundant.jpg",
	}

	service := NewFinalizationService(repo, nil, promoter)

	result, err := service.finalize(
		context.Background(),
		"users",
		42,
		nil,
		finalizeTestRequest(),
		"version-123",
	)
	if err != nil {
		t.Fatal(err)
	}
	if result.ID != existing.ID {
		t.Fatalf("expected existing ID %d, got %d", existing.ID, result.ID)
	}
	if promoter.deleteFinalCalls != 1 {
		t.Fatal("redundant promoted copy must be deleted")
	}
	if promoter.deletedFinalKey != "media/users/42/redundant.jpg" {
		t.Fatalf("wrong object deleted: %s", promoter.deletedFinalKey)
	}
	if promoter.deletePendingCalls != 0 {
		t.Fatal("duplicate must not delete the pending upload")
	}
}

func TestFinalizationService_DatabaseFailureCleansUp(t *testing.T) {
	dbErr := errors.New("database unavailable")

	repo := &finalizeTestRepository{
		err: dbErr,
	}
	promoter := &finalizeTestPromoter{
		finalKey: "media/users/42/new.jpg",
	}

	service := NewFinalizationService(repo, nil, promoter)

	_, err := service.finalize(
		context.Background(),
		"users",
		42,
		nil,
		finalizeTestRequest(),
		"version-123",
	)

	if !errors.Is(err, dbErr) {
		t.Fatalf("expected database error, got %v", err)
	}
	if promoter.deleteFinalCalls != 1 {
		t.Fatal("failed registration must clean up promoted object")
	}
	if promoter.deletedFinalKey != promoter.finalKey {
		t.Fatal("cleanup targeted the wrong object")
	}
	if promoter.deletePendingCalls != 0 {
		t.Fatal("pending upload should remain available for retry")
	}
}

func TestFinalizationService_PromotionFailure(t *testing.T) {
	promotionErr := errors.New("S3 copy failed")

	repo := &finalizeTestRepository{}
	promoter := &finalizeTestPromoter{
		promoteErr: promotionErr,
	}

	service := NewFinalizationService(repo, nil, promoter)

	_, err := service.finalize(
		context.Background(),
		"users",
		42,
		nil,
		finalizeTestRequest(),
		"version-123",
	)

	if !errors.Is(err, promotionErr) {
		t.Fatalf("expected promotion error, got %v", err)
	}
	if repo.calls != 0 {
		t.Fatal("database registration must not run after promotion failure")
	}
	if promoter.deleteFinalCalls != 0 {
		t.Fatal("no final object should be deleted")
	}
}
