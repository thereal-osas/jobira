package bookings

import (
	"context"
	"errors"
	"testing"

	reputationdomain "github.com/rodrigueghenda/jobira/internal/domain/reputation"
)

type mockRepeatClientCounter struct {
	count  int
	err    error
	calls  int
	lastID uint
}

func (m *mockRepeatClientCounter) CountRepeatClients(
	ctx context.Context,
	cleanerID uint,
) (int, error) {
	m.calls++
	m.lastID = cleanerID
	return m.count, m.err
}

func TestBookingXPRepeatClientMilestone(t *testing.T) {
	tests := []struct {
		name               string
		repeatCount        int
		repeatErr          error
		expectedRepeatXP   bool
		expectedCountCalls int
	}{
		{
			name:               "no repeat clients",
			repeatCount:        0,
			expectedRepeatXP:   false,
			expectedCountCalls: 1,
		},
		{
			name:               "first repeat client",
			repeatCount:        1,
			expectedRepeatXP:   true,
			expectedCountCalls: 1,
		},
		{
			name:               "multiple repeat clients",
			repeatCount:        3,
			expectedRepeatXP:   true,
			expectedCountCalls: 1,
		},
		{
			name:               "repeat client query fails",
			repeatErr:          errors.New("database unavailable"),
			expectedRepeatXP:   false,
			expectedCountCalls: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			awarder := &mockBookingXPAwarder{}

			confirmedCounter := &mockConfirmedBookingCounter{
				count: 1,
			}

			repeatCounter := &mockRepeatClientCounter{
				count: tt.repeatCount,
				err:   tt.repeatErr,
			}

			service := NewService(
				&mockRepository{},
				nil, nil, nil, nil, nil, nil,
			)

			service.SetXPMilestoneAwarder(
				awarder,
				confirmedCounter,
			)
			service.SetRepeatClientCounter(repeatCounter)

			service.awardBookingMilestones(
				context.Background(),
				42,
				3,
			)

			if repeatCounter.calls != tt.expectedCountCalls {
				t.Fatalf(
					"expected %d repeat-client counter calls, got %d",
					tt.expectedCountCalls,
					repeatCounter.calls,
				)
			}

			if repeatCounter.lastID != 42 {
				t.Fatalf(
					"expected cleaner ID 42, got %d",
					repeatCounter.lastID,
				)
			}

			foundRepeatXP := false

			for _, event := range awarder.events {
				if event == reputationdomain.XPFirstRepeatClient {
					foundRepeatXP = true
				}
			}

			if foundRepeatXP != tt.expectedRepeatXP {
				t.Fatalf(
					"expected repeat-client XP=%v, got %v",
					tt.expectedRepeatXP,
					foundRepeatXP,
				)
			}

			expectedAwards := 1
			if tt.expectedRepeatXP {
				expectedAwards++
			}

			if awarder.calls != expectedAwards {
				t.Fatalf(
					"expected %d XP award calls, got %d",
					expectedAwards,
					awarder.calls,
				)
			}
		})
	}
}

func TestBookingXPRepeatClient_NoConfirmedBookings(t *testing.T) {
	awarder := &mockBookingXPAwarder{}
	confirmedCounter := &mockConfirmedBookingCounter{count: 0}
	repeatCounter := &mockRepeatClientCounter{count: 1}

	service := NewService(
		&mockRepository{},
		nil, nil, nil, nil, nil, nil,
	)

	service.SetXPMilestoneAwarder(awarder, confirmedCounter)
	service.SetRepeatClientCounter(repeatCounter)

	service.awardBookingMilestones(
		context.Background(),
		42,
		5,
	)

	if awarder.calls != 0 {
		t.Fatal("XP must not be awarded without confirmed bookings")
	}

	if repeatCounter.calls != 0 {
		t.Fatal("repeat-client query must not run without confirmed bookings")
	}
}

func TestBookingXPRepeatClient_MissingCounter(t *testing.T) {
	awarder := &mockBookingXPAwarder{}
	confirmedCounter := &mockConfirmedBookingCounter{count: 1}

	service := NewService(
		&mockRepository{},
		nil, nil, nil, nil, nil, nil,
	)

	service.SetXPMilestoneAwarder(awarder, confirmedCounter)

	service.awardBookingMilestones(
		context.Background(),
		42,
		3,
	)

	if awarder.calls != 1 {
		t.Fatalf(
			"expected first-job XP only, got %d awards",
			awarder.calls,
		)
	}
}

func TestBookingXPRepeatClient_AwardFailure(t *testing.T) {
	awarder := &mockBookingXPAwarder{
		err: errors.New("XP unavailable"),
	}
	confirmedCounter := &mockConfirmedBookingCounter{count: 1}
	repeatCounter := &mockRepeatClientCounter{count: 1}

	service := NewService(
		&mockRepository{},
		nil, nil, nil, nil, nil, nil,
	)

	service.SetXPMilestoneAwarder(awarder, confirmedCounter)
	service.SetRepeatClientCounter(repeatCounter)

	service.awardBookingMilestones(
		context.Background(),
		42,
		3,
	)

	if awarder.calls != 2 {
		t.Fatalf(
			"expected both XP award attempts, got %d",
			awarder.calls,
		)
	}
}
