package verifications

import (
	"context"
	"errors"
	"testing"

	reputationdomain "github.com/rodrigueghenda/jobira/internal/domain/reputation"
)

type xpReviewRepository struct {
	*MockRepository
	reviewErr error
	getErr    error
	request   *VerificationRequest
}

func (r *xpReviewRepository) Review(
	ctx context.Context,
	requestID uint,
	status string,
	adminNotes string,
	adminID uint,
) error {
	if r.reviewErr != nil {
		return r.reviewErr
	}

	if r.request != nil {
		r.request.Status = status
	}

	return nil
}

func (r *xpReviewRepository) GetByID(
	ctx context.Context,
	requestID uint,
) (*VerificationRequest, error) {
	if r.getErr != nil {
		return nil, r.getErr
	}

	return r.request, nil
}

func TestReviewXP_ApprovedVerification(t *testing.T) {
	tests := []struct {
		name             string
		verificationType string
		wantEvent        reputationdomain.XPEvent
	}{
		{"identity", VerificationTypeID, reputationdomain.XPIdentityVerified},
		{"right to work", VerificationTypeRightToWork, reputationdomain.XPRightToWorkVerified},
		{"DBS", VerificationTypeDBS, reputationdomain.XPDBSVerified},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &xpReviewRepository{
				MockRepository: &MockRepository{},
				request: &VerificationRequest{
					ID:               10,
					UserID:           42,
					VerificationType: tt.verificationType,
					Status:           StatusPending,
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
				t.Fatalf("expected approved status, got %s", result.Status)
			}

			if awarder.calls != 1 {
				t.Fatalf("expected one XP award, got %d", awarder.calls)
			}

			if awarder.actorType != reputationdomain.XPActorCleaner ||
				awarder.actorID != 42 ||
				awarder.event != tt.wantEvent {
				t.Fatalf(
					"unexpected XP award: actor=%s id=%d event=%s",
					awarder.actorType,
					awarder.actorID,
					awarder.event,
				)
			}
		})
	}
}

func TestReviewXP_RejectedVerification(t *testing.T) {
	repo := &xpReviewRepository{
		MockRepository: &MockRepository{},
		request: &VerificationRequest{
			ID:               10,
			UserID:           42,
			VerificationType: VerificationTypeID,
			Status:           StatusPending,
		},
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
			Status: StatusRejected,
		},
	)
	if err != nil {
		t.Fatalf("unexpected review error: %v", err)
	}

	if awarder.calls != 0 {
		t.Fatalf("rejected verification must not award XP")
	}
}

func TestReviewXP_FailedReviewDoesNotAward(t *testing.T) {
	repo := &xpReviewRepository{
		MockRepository: &MockRepository{},
		reviewErr:      errors.New("database update failed"),
		request: &VerificationRequest{
			ID:               10,
			UserID:           42,
			VerificationType: VerificationTypeID,
			Status:           StatusPending,
		},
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
		t.Fatal("expected review failure")
	}

	if awarder.calls != 0 {
		t.Fatal("failed review must not award XP")
	}
}

func TestReviewXP_FailedReloadDoesNotAward(t *testing.T) {
	repo := &xpReviewRepository{
		MockRepository: &MockRepository{},
		getErr:         errors.New("reload failed"),
		request: &VerificationRequest{
			ID:               10,
			UserID:           42,
			VerificationType: VerificationTypeID,
			Status:           StatusPending,
		},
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
		t.Fatal("expected reload failure")
	}

	if awarder.calls != 0 {
		t.Fatal("failed reload must not award XP")
	}
}

func TestReviewXP_XPFailureDoesNotFailApproval(t *testing.T) {
	repo := &xpReviewRepository{
		MockRepository: &MockRepository{},
		request: &VerificationRequest{
			ID:               10,
			UserID:           42,
			VerificationType: VerificationTypeID,
			Status:           StatusPending,
		},
	}

	awarder := &mockVerificationXPAwarder{
		err: errors.New("XP database unavailable"),
	}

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
		t.Fatalf("XP failure should not fail approval: %v", err)
	}

	if result.Status != StatusApproved {
		t.Fatal("verification should remain approved")
	}

	if awarder.calls != 1 {
		t.Fatal("expected one XP attempt")
	}
}
