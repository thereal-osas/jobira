package bookings

import (
	"context"
	"errors"
	"testing"

	reputationdomain "github.com/rodrigueghenda/jobira/internal/domain/reputation"
)

type mockCompanyPlacementCounter struct {
	count  int
	err    error
	calls  int
	lastID uint
}

func (m *mockCompanyPlacementCounter) CountCompanyCompletedPlacements(
	ctx context.Context,
	companyID uint,
) (int, error) {
	m.calls++
	m.lastID = companyID
	return m.count, m.err
}

func TestCompanyPlacementMilestone(t *testing.T) {
	companyID := uint(25)

	tests := []struct {
		name           string
		companyID      *uint
		count          int
		counterErr     error
		awardErr       error
		expectedCalls  int
		expectedCounts int
	}{
		{
			name:           "first completed placement",
			companyID:      &companyID,
			count:          1,
			expectedCalls:  1,
			expectedCounts: 1,
		},
		{
			name: "solo cleaner without company",
		},
		{
			name:           "no completed placements",
			companyID:      &companyID,
			count:          0,
			expectedCounts: 1,
		},
		{
			name:           "placement counter failure",
			companyID:      &companyID,
			counterErr:     errors.New("database unavailable"),
			expectedCounts: 1,
		},
		{
			name:           "XP award failure",
			companyID:      &companyID,
			count:          1,
			awardErr:       errors.New("XP unavailable"),
			expectedCalls:  1,
			expectedCounts: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			awarder := &mockBookingXPAwarder{
				err: tt.awardErr,
			}

			counter := &mockCompanyPlacementCounter{
				count: tt.count,
				err:   tt.counterErr,
			}

			service := NewService(
				&mockRepository{},
				nil, nil, nil, nil, nil, nil,
			)

			service.SetXPMilestoneAwarder(awarder, nil)
			service.SetCompanyPlacementCounter(counter)

			booking := &Booking{
				ID:                10,
				CleanerID:         30,
				ProviderCompanyID: tt.companyID,
			}

			service.awardCompanyPlacementMilestone(
				context.Background(),
				booking,
			)

			if awarder.calls != tt.expectedCalls {
				t.Fatalf(
					"expected %d XP calls, got %d",
					tt.expectedCalls,
					awarder.calls,
				)
			}

			if counter.calls != tt.expectedCounts {
				t.Fatalf(
					"expected %d counter calls, got %d",
					tt.expectedCounts,
					counter.calls,
				)
			}

			if tt.expectedCalls > 0 {
				if awarder.actorType != reputationdomain.XPActorCompany {
					t.Fatal("expected company XP actor")
				}

				if awarder.actorID != companyID {
					t.Fatalf(
						"expected company ID %d, got %d",
						companyID,
						awarder.actorID,
					)
				}

				if awarder.event != reputationdomain.XPFirstPlacementCompleted {
					t.Fatalf(
						"unexpected XP event: %s",
						awarder.event,
					)
				}
			}
		})
	}
}

func TestCompanyPlacementMilestone_Disabled(t *testing.T) {
	companyID := uint(25)

	service := NewService(
		&mockRepository{},
		nil, nil, nil, nil, nil, nil,
	)

	service.awardCompanyPlacementMilestone(
		context.Background(),
		&Booking{
			ProviderCompanyID: &companyID,
		},
	)
}
