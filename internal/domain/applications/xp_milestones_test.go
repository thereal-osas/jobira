package applications

import (
	"context"
	"errors"
	"testing"

	reputationdomain "github.com/rodrigueghenda/jobira/internal/domain/reputation"
)

type mockApplicationXPAwarder struct {
	events   []reputationdomain.XPEvent
	actorIDs []uint
	err      error
}

func (m *mockApplicationXPAwarder) AwardMilestone(
	ctx context.Context,
	actorType reputationdomain.XPActorType,
	actorID uint,
	event reputationdomain.XPEvent,
) (bool, error) {
	if actorType != reputationdomain.XPActorCleaner {
		return false, errors.New("unexpected XP actor type")
	}

	m.events = append(m.events, event)
	m.actorIDs = append(m.actorIDs, actorID)

	if m.err != nil {
		return false, m.err
	}

	return true, nil
}

func TestApplicationXPMilestones(t *testing.T) {
	tests := []struct {
		name     string
		jobIDs   []uint
		expected []reputationdomain.XPEvent
	}{
		{
			name:   "no applications",
			jobIDs: nil,
		},
		{
			name:   "first application",
			jobIDs: []uint{10},
			expected: []reputationdomain.XPEvent{
				reputationdomain.XPFirstApplication,
			},
		},
		{
			name:   "two applications",
			jobIDs: []uint{10, 20},
			expected: []reputationdomain.XPEvent{
				reputationdomain.XPFirstApplication,
			},
		},
		{
			name:   "three applications",
			jobIDs: []uint{10, 20, 30},
			expected: []reputationdomain.XPEvent{
				reputationdomain.XPFirstApplication,
				reputationdomain.XPThreeApplications,
			},
		},
		{
			name:   "duplicate job does not count",
			jobIDs: []uint{10, 10, 20},
			expected: []reputationdomain.XPEvent{
				reputationdomain.XPFirstApplication,
			},
		},
		{
			name:   "four distinct applications",
			jobIDs: []uint{10, 20, 30, 40},
			expected: []reputationdomain.XPEvent{
				reputationdomain.XPFirstApplication,
				reputationdomain.XPThreeApplications,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &MockRepository{
				ListByCleanerIDFunc: func(
					ctx context.Context,
					cleanerID uint,
				) ([]Application, error) {
					var applications []Application

					for _, jobID := range tt.jobIDs {
						applications = append(
							applications,
							Application{
								JobID: jobID,
							},
						)
					}

					return applications, nil
				},
			}

			awarder := &mockApplicationXPAwarder{}

			service := NewService(
				repo, nil, nil, nil, nil, nil,
			)
			service.SetXPMilestoneAwarder(awarder)

			service.awardApplicationMilestones(
				context.Background(),
				42,
			)

			if len(awarder.events) != len(tt.expected) {
				t.Fatalf(
					"expected %d awards, got %d",
					len(tt.expected),
					len(awarder.events),
				)
			}

			for i, expected := range tt.expected {
				if awarder.events[i] != expected {
					t.Errorf(
						"award %d: expected %s, got %s",
						i,
						expected,
						awarder.events[i],
					)
				}

				if awarder.actorIDs[i] != 42 {
					t.Errorf(
						"expected cleaner ID 42, got %d",
						awarder.actorIDs[i],
					)
				}
			}
		})
	}
}

func TestApplicationXPMilestones_RepositoryError(t *testing.T) {
	repo := &MockRepository{
		ListByCleanerIDFunc: func(
			ctx context.Context,
			cleanerID uint,
		) ([]Application, error) {
			return nil, errors.New("database unavailable")
		},
	}

	awarder := &mockApplicationXPAwarder{}
	service := NewService(repo, nil, nil, nil, nil, nil)
	service.SetXPMilestoneAwarder(awarder)

	service.awardApplicationMilestones(context.Background(), 42)

	if len(awarder.events) != 0 {
		t.Fatal("XP must not be awarded when application lookup fails")
	}
}

func TestApplicationXPMilestones_AwardFailure(t *testing.T) {
	repo := &MockRepository{
		ListByCleanerIDFunc: func(
			ctx context.Context,
			cleanerID uint,
		) ([]Application, error) {
			return []Application{{JobID: 10}}, nil
		},
	}

	awarder := &mockApplicationXPAwarder{
		err: errors.New("XP database unavailable"),
	}

	service := NewService(repo, nil, nil, nil, nil, nil)
	service.SetXPMilestoneAwarder(awarder)

	// XP failure should be logged, not returned as an application error.
	service.awardApplicationMilestones(context.Background(), 42)

	if len(awarder.events) != 1 {
		t.Fatal("expected one XP award attempt")
	}
}

func TestApplicationXPMilestones_Disabled(t *testing.T) {
	service := NewService(
		&MockRepository{},
		nil, nil, nil, nil, nil,
	)

	// No XP service configured. Must be safe.
	service.awardApplicationMilestones(context.Background(), 42)
}
