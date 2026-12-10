package verifications

import (
	"context"
	"errors"
	"testing"
	"time"

	reputationdomain "github.com/rodrigueghenda/jobira/internal/domain/reputation"
	usersdomain "github.com/rodrigueghenda/jobira/internal/domain/users"
)

type mockVerificationXPAwarder struct {
	calls     int
	actorType reputationdomain.XPActorType
	actorID   uint
	event     reputationdomain.XPEvent
	err       error
}

func (m *mockVerificationXPAwarder) AwardMilestone(
	ctx context.Context,
	actorType reputationdomain.XPActorType,
	actorID uint,
	event reputationdomain.XPEvent,
) (bool, error) {
	m.calls++
	m.actorType = actorType
	m.actorID = actorID
	m.event = event

	if m.err != nil {
		return false, m.err
	}

	return true, nil
}

func TestAwardVerificationMilestone_ApprovedTypes(t *testing.T) {
	tests := []struct {
		name             string
		verificationType string
		wantEvent        reputationdomain.XPEvent
	}{
		{
			name:             "identity",
			verificationType: VerificationTypeID,
			wantEvent:        reputationdomain.XPIdentityVerified,
		},
		{
			name:             "right to work",
			verificationType: VerificationTypeRightToWork,
			wantEvent:        reputationdomain.XPRightToWorkVerified,
		},
		{
			name:             "DBS",
			verificationType: VerificationTypeDBS,
			wantEvent:        reputationdomain.XPDBSVerified,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			awarder := &mockVerificationXPAwarder{}
			service := &Service{}
			service.SetXPMilestoneAwarder(awarder)
			service.SetXPUserLookup(&mockVerificationXPUserLookup{
				role: "cleaner",
			})

			request := &VerificationRequest{
				UserID:           42,
				VerificationType: tt.verificationType,
				Status:           StatusApproved,
			}

			service.awardVerificationMilestone(
				context.Background(),
				request,
			)

			if awarder.calls != 1 {
				t.Fatalf("expected 1 XP call, got %d", awarder.calls)
			}

			if awarder.actorType != reputationdomain.XPActorCleaner {
				t.Fatalf("unexpected actor type: %s", awarder.actorType)
			}

			if awarder.actorID != 42 {
				t.Fatalf("expected cleaner 42, got %d", awarder.actorID)
			}

			if awarder.event != tt.wantEvent {
				t.Fatalf(
					"expected event %s, got %s",
					tt.wantEvent,
					awarder.event,
				)
			}
		})
	}
}

func TestAwardVerificationMilestone_SkipsIneligibleRequests(t *testing.T) {
	expired := time.Now().Add(-time.Hour)
	future := time.Now().Add(time.Hour)

	tests := []struct {
		name    string
		request *VerificationRequest
	}{
		{"nil request", nil},
		{
			name: "pending",
			request: &VerificationRequest{
				UserID:           42,
				VerificationType: VerificationTypeID,
				Status:           StatusPending,
			},
		},
		{
			name: "rejected",
			request: &VerificationRequest{
				UserID:           42,
				VerificationType: VerificationTypeID,
				Status:           StatusRejected,
			},
		},
		{
			name: "expired",
			request: &VerificationRequest{
				UserID:           42,
				VerificationType: VerificationTypeRightToWork,
				Status:           StatusApproved,
				ExpiredAt:        &expired,
			},
		},
		{
			name: "insurance",
			request: &VerificationRequest{
				UserID:           42,
				VerificationType: VerificationTypeInsurance,
				Status:           StatusApproved,
			},
		},
		{
			name: "zero user ID",
			request: &VerificationRequest{
				UserID:           0,
				VerificationType: VerificationTypeDBS,
				Status:           StatusApproved,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			awarder := &mockVerificationXPAwarder{}
			service := &Service{}
			service.SetXPMilestoneAwarder(awarder)
			service.SetXPUserLookup(&mockVerificationXPUserLookup{
				role: "cleaner",
			})

			service.awardVerificationMilestone(
				context.Background(),
				tt.request,
			)

			if awarder.calls != 0 {
				t.Fatalf("expected no XP calls, got %d", awarder.calls)
			}
		})
	}

	t.Run("valid future expiry", func(t *testing.T) {
		awarder := &mockVerificationXPAwarder{}
		service := &Service{}
		service.SetXPMilestoneAwarder(awarder)
		service.SetXPUserLookup(&mockVerificationXPUserLookup{
			role: "cleaner",
		})

		service.awardVerificationMilestone(
			context.Background(),
			&VerificationRequest{
				UserID:           42,
				VerificationType: VerificationTypeRightToWork,
				Status:           StatusApproved,
				ExpiredAt:        &future,
			},
		)

		if awarder.calls != 1 {
			t.Fatalf("expected 1 XP call, got %d", awarder.calls)
		}
	})
}

func TestAwardVerificationMilestone_NoAwarder(t *testing.T) {
	service := &Service{}

	service.awardVerificationMilestone(
		context.Background(),
		&VerificationRequest{
			UserID:           42,
			VerificationType: VerificationTypeID,
			Status:           StatusApproved,
		},
	)
}

func TestAwardVerificationMilestone_XPFailureDoesNotPanic(t *testing.T) {
	awarder := &mockVerificationXPAwarder{
		err: errors.New("XP database unavailable"),
	}

	service := &Service{}
	service.SetXPMilestoneAwarder(awarder)
	service.SetXPUserLookup(&mockVerificationXPUserLookup{
		role: "cleaner",
	})

	service.awardVerificationMilestone(
		context.Background(),
		&VerificationRequest{
			UserID:           42,
			VerificationType: VerificationTypeID,
			Status:           StatusApproved,
		},
	)

	if awarder.calls != 1 {
		t.Fatalf("expected 1 XP attempt, got %d", awarder.calls)
	}
}

type mockVerificationXPUserLookup struct {
	role string
	err  error
}

func (m *mockVerificationXPUserLookup) GetByID(
	ctx context.Context,
	id uint,
) (*usersdomain.User, error) {
	if m.err != nil {
		return nil, m.err
	}

	return &usersdomain.User{
		ID:   id,
		Role: m.role,
	}, nil
}
