package verifications

import (
	"context"
	"errors"
	"testing"

	reputationdomain "github.com/rodrigueghenda/jobira/internal/domain/reputation"
)

type xpEnhancedReviewRepository struct {
	*MockRepository

	reviewErr error
	getErr    error
	calls     int
}

func (r *xpEnhancedReviewRepository) ReviewWithEvidence(
	ctx context.Context,
	requestID uint,
	adminID uint,
	req ReviewVerificationRequest,
) error {
	r.calls++

	if r.reviewErr != nil {
		return r.reviewErr
	}

	if r.request == nil {
		return ErrVerificationNotFound
	}

	if r.request.Status != StatusPending {
		return ErrVerificationAlreadyReviewed
	}

	r.request.Status = req.Status
	return nil
}

func (r *xpEnhancedReviewRepository) GetByID(
	ctx context.Context,
	requestID uint,
) (*VerificationRequest, error) {
	if r.getErr != nil {
		return nil, r.getErr
	}

	return r.request, nil
}

func TestEnhancedReviewXP_ApprovedCleaner(t *testing.T) {
	repo := &xpEnhancedReviewRepository{
		MockRepository: &MockRepository{
			request: &VerificationRequest{
				ID:               10,
				UserID:           42,
				VerificationType: VerificationTypeID,
				Status:           StatusPending,
			},
		},
	}

	awarder := &mockVerificationXPAwarder{}
	service := NewService(repo)

	service.SetXPMilestoneAwarder(awarder)
	service.SetXPUserLookup(&mockVerificationXPUserLookup{
		role: "cleaner",
	})

	result, err := service.Review(
		context.Background(),
		10,
		99,
		ReviewVerificationRequest{
			Status: StatusApproved,
		},
	)

	if err != nil {
		t.Fatalf("unexpected review error: %v", err)
	}

	if result.Status != StatusApproved {
		t.Fatalf("expected approved, got %s", result.Status)
	}

	if repo.calls != 1 {
		t.Fatalf("expected enhanced review call, got %d", repo.calls)
	}

	if awarder.calls != 1 {
		t.Fatalf("expected one XP award, got %d", awarder.calls)
	}

	if awarder.event != reputationdomain.XPIdentityVerified {
		t.Fatalf("unexpected XP event: %s", awarder.event)
	}
}

func TestEnhancedReviewXP_AlreadyReviewedDoesNotAwardAgain(t *testing.T) {
	repo := &xpEnhancedReviewRepository{
		MockRepository: &MockRepository{
			request: &VerificationRequest{
				ID:               10,
				UserID:           42,
				VerificationType: VerificationTypeDBS,
				Status:           StatusPending,
			},
		},
	}

	awarder := &mockVerificationXPAwarder{}
	service := NewService(repo)

	service.SetXPMilestoneAwarder(awarder)
	service.SetXPUserLookup(&mockVerificationXPUserLookup{
		role: "cleaner",
	})

	req := ReviewVerificationRequest{
		Status: StatusApproved,
	}

	_, err := service.Review(context.Background(), 10, 99, req)
	if err != nil {
		t.Fatalf("first approval failed: %v", err)
	}

	_, err = service.Review(context.Background(), 10, 99, req)

	if !errors.Is(err, ErrVerificationAlreadyReviewed) {
		t.Fatalf("expected already reviewed error, got %v", err)
	}

	if awarder.calls != 1 {
		t.Fatalf("expected one total XP award, got %d", awarder.calls)
	}
}

func TestEnhancedReviewXP_FailedApprovalDoesNotAward(t *testing.T) {
	repo := &xpEnhancedReviewRepository{
		MockRepository: &MockRepository{
			request: &VerificationRequest{
				ID:               10,
				UserID:           42,
				VerificationType: VerificationTypeRightToWork,
				Status:           StatusPending,
			},
		},
		reviewErr: errors.New("database failure"),
	}

	awarder := &mockVerificationXPAwarder{}
	service := NewService(repo)

	service.SetXPMilestoneAwarder(awarder)
	service.SetXPUserLookup(&mockVerificationXPUserLookup{
		role: "cleaner",
	})

	_, err := service.Review(
		context.Background(),
		10,
		99,
		ReviewVerificationRequest{
			Status: StatusApproved,
		},
	)

	if err == nil {
		t.Fatal("expected review error")
	}

	if awarder.calls != 0 {
		t.Fatalf("expected no XP awards, got %d", awarder.calls)
	}
}

func TestEnhancedReviewXP_ClientReceivesNoCleanerXP(t *testing.T) {
	repo := &xpEnhancedReviewRepository{
		MockRepository: &MockRepository{
			request: &VerificationRequest{
				ID:               10,
				UserID:           42,
				VerificationType: VerificationTypeID,
				Status:           StatusPending,
			},
		},
	}

	awarder := &mockVerificationXPAwarder{}
	service := NewService(repo)

	service.SetXPMilestoneAwarder(awarder)
	service.SetXPUserLookup(&mockVerificationXPUserLookup{
		role: "client",
	})

	result, err := service.Review(
		context.Background(),
		10,
		99,
		ReviewVerificationRequest{
			Status: StatusApproved,
		},
	)

	if err != nil {
		t.Fatalf("unexpected approval error: %v", err)
	}

	if result.Status != StatusApproved {
		t.Fatal("verification should still be approved")
	}

	if awarder.calls != 0 {
		t.Fatal("client must not receive cleaner XP")
	}
}
