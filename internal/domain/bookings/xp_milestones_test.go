package bookings

import (
	"context"
	"errors"
	"testing"

	reputationdomain "github.com/rodrigueghenda/jobira/internal/domain/reputation"
)

type mockBookingXPAwarder struct {
	calls     int
	actorType reputationdomain.XPActorType
	actorID   uint
	event     reputationdomain.XPEvent
	events    []reputationdomain.XPEvent
	err       error
}

func (m *mockBookingXPAwarder) AwardMilestone(
	ctx context.Context,
	actorType reputationdomain.XPActorType,
	actorID uint,
	event reputationdomain.XPEvent,
) (bool, error) {
	m.calls++
	m.actorType = actorType
	m.actorID = actorID
	m.event = event
	m.events = append(m.events, event)

	if m.err != nil {
		return false, m.err
	}

	return true, nil
}

type mockConfirmedBookingCounter struct {
	count  int
	err    error
	calls  int
	lastID uint
}

func (m *mockConfirmedBookingCounter) CountClientConfirmedBookings(
	ctx context.Context,
	cleanerID uint,
) (int, error) {
	m.calls++
	m.lastID = cleanerID
	return m.count, m.err
}

func TestBookingXPMilestones(t *testing.T) {
	tests := []struct {
		name           string
		count          int
		rating         int
		counterErr     error
		awardErr       error
		expectedEvents []reputationdomain.XPEvent
	}{
		{
			name:   "no confirmed bookings",
			count:  0,
			rating: 5,
		},
		{
			name:   "first booking with five stars",
			count:  1,
			rating: 5,
			expectedEvents: []reputationdomain.XPEvent{
				reputationdomain.XPFirstJob,
				reputationdomain.XPFirstPositiveReview,
			},
		},
		{
			name:   "first booking with four stars",
			count:  1,
			rating: 4,
			expectedEvents: []reputationdomain.XPEvent{
				reputationdomain.XPFirstJob,
				reputationdomain.XPFirstPositiveReview,
			},
		},
		{
			name:   "first booking with three stars",
			count:  1,
			rating: 3,
			expectedEvents: []reputationdomain.XPEvent{
				reputationdomain.XPFirstJob,
			},
		},
		{
			name:   "first booking with one star",
			count:  1,
			rating: 1,
			expectedEvents: []reputationdomain.XPEvent{
				reputationdomain.XPFirstJob,
			},
		},
		{
			name:   "existing bookings with positive review",
			count:  5,
			rating: 5,
			expectedEvents: []reputationdomain.XPEvent{
				reputationdomain.XPFirstJob,
				reputationdomain.XPFirstPositiveReview,
			},
		},
		{
			name:       "counter failure",
			rating:     5,
			counterErr: errors.New("database unavailable"),
		},
		{
			name:     "XP award failure does not stop other milestones",
			count:    1,
			rating:   5,
			awardErr: errors.New("XP database unavailable"),
			expectedEvents: []reputationdomain.XPEvent{
				reputationdomain.XPFirstJob,
				reputationdomain.XPFirstPositiveReview,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			awarder := &mockBookingXPAwarder{
				err: tt.awardErr,
			}

			counter := &mockConfirmedBookingCounter{
				count: tt.count,
				err:   tt.counterErr,
			}

			service := NewService(
				&mockRepository{},
				nil, nil, nil, nil, nil, nil,
			)

			service.SetXPMilestoneAwarder(awarder, counter)

			service.awardBookingMilestones(
				context.Background(),
				42,
				tt.rating,
			)

			if awarder.calls != len(tt.expectedEvents) {
				t.Fatalf(
					"expected %d XP award calls, got %d",
					len(tt.expectedEvents),
					awarder.calls,
				)
			}

			if counter.calls != 1 {
				t.Fatalf(
					"expected one counter call, got %d",
					counter.calls,
				)
			}

			if counter.lastID != 42 {
				t.Fatalf(
					"expected cleaner ID 42, got %d",
					counter.lastID,
				)
			}

			for i, expected := range tt.expectedEvents {
				if awarder.events[i] != expected {
					t.Fatalf(
						"event %d: expected %s, got %s",
						i,
						expected,
						awarder.events[i],
					)
				}
			}

			if awarder.calls > 0 {
				if awarder.actorType != reputationdomain.XPActorCleaner {
					t.Fatal("expected cleaner XP actor")
				}

				if awarder.actorID != 42 {
					t.Fatal("expected cleaner ID 42")
				}
			}
		})
	}
}

func TestBookingXPMilestones_Disabled(t *testing.T) {
	service := NewService(
		&mockRepository{},
		nil, nil, nil, nil, nil, nil,
	)

	service.awardBookingMilestones(
		context.Background(),
		42,
		5,
	)
}

func TestBookingXPMilestones_MissingCounter(t *testing.T) {
	service := NewService(
		&mockRepository{},
		nil, nil, nil, nil, nil, nil,
	)

	awarder := &mockBookingXPAwarder{}
	service.SetXPMilestoneAwarder(awarder, nil)

	service.awardBookingMilestones(
		context.Background(),
		42,
		5,
	)

	if awarder.calls != 0 {
		t.Fatal("XP must not be awarded without a booking counter")
	}
}
