package recruitment

import (
	"context"
	"errors"
	"testing"

	reputationdomain "github.com/rodrigueghenda/jobira/internal/domain/reputation"
)

type mockHiringXPCounter struct {
	totalHires     int
	candidateHires int
	err            error
}

func (m *mockHiringXPCounter) CountConfirmedHires(
	ctx context.Context,
	companyID uint,
) (int, error) {
	return m.totalHires, m.err
}

func (m *mockHiringXPCounter) CountConfirmedHiresForCandidate(
	ctx context.Context,
	companyID uint,
	candidateID uint,
) (int, error) {
	return m.candidateHires, m.err
}

type mockHiringXPAwarder struct {
	events []reputationdomain.XPEvent
	err    error
}

func (m *mockHiringXPAwarder) AwardMilestone(
	ctx context.Context,
	actorType reputationdomain.XPActorType,
	actorID uint,
	event reputationdomain.XPEvent,
) (bool, error) {
	if actorType != reputationdomain.XPActorCompany {
		return false, errors.New("wrong actor type")
	}

	m.events = append(m.events, event)

	if m.err != nil {
		return false, m.err
	}

	return true, nil
}

func TestHiringXPMilestones(t *testing.T) {
	tests := []struct {
		name           string
		totalHires     int
		candidateHires int
		expected       []reputationdomain.XPEvent
	}{
		{
			name:           "no confirmed hires",
			totalHires:     0,
			candidateHires: 0,
		},
		{
			name:           "first hire",
			totalHires:     1,
			candidateHires: 1,
			expected: []reputationdomain.XPEvent{
				reputationdomain.XPFirstHire,
			},
		},
		{
			name:           "second hire",
			totalHires:     2,
			candidateHires: 1,
			expected: []reputationdomain.XPEvent{
				reputationdomain.XPFirstHire,
			},
		},
		{
			name:           "third hire",
			totalHires:     3,
			candidateHires: 1,
			expected: []reputationdomain.XPEvent{
				reputationdomain.XPFirstHire,
				reputationdomain.XPThreeHires,
			},
		},
		{
			name:           "repeat hire",
			totalHires:     2,
			candidateHires: 2,
			expected: []reputationdomain.XPEvent{
				reputationdomain.XPFirstHire,
				reputationdomain.XPFirstRehire,
			},
		},
		{
			name:           "all hiring milestones",
			totalHires:     3,
			candidateHires: 2,
			expected: []reputationdomain.XPEvent{
				reputationdomain.XPFirstHire,
				reputationdomain.XPThreeHires,
				reputationdomain.XPFirstRehire,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			counter := &mockHiringXPCounter{
				totalHires:     tt.totalHires,
				candidateHires: tt.candidateHires,
			}

			awarder := &mockHiringXPAwarder{}

			service := NewHiringXPMilestoneService(
				counter,
				awarder,
			)

			err := service.Reconcile(
				context.Background(),
				7,
				80,
			)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if len(awarder.events) != len(tt.expected) {
				t.Fatalf(
					"expected %d awards, got %d",
					len(tt.expected),
					len(awarder.events),
				)
			}

			for i, event := range tt.expected {
				if awarder.events[i] != event {
					t.Fatalf(
						"expected event %s, got %s",
						event,
						awarder.events[i],
					)
				}
			}
		})
	}
}

func TestHiringXPInvalidInput(t *testing.T) {
	service := NewHiringXPMilestoneService(
		&mockHiringXPCounter{},
		&mockHiringXPAwarder{},
	)

	err := service.Reconcile(
		context.Background(),
		0,
		80,
	)

	if !errors.Is(err, ErrInvalidOutcome) {
		t.Fatalf("expected ErrInvalidOutcome, got %v", err)
	}
}

func TestHiringXPDatabaseError(t *testing.T) {
	databaseErr := errors.New("database unavailable")

	service := NewHiringXPMilestoneService(
		&mockHiringXPCounter{
			err: databaseErr,
		},
		&mockHiringXPAwarder{},
	)

	err := service.Reconcile(
		context.Background(),
		7,
		80,
	)

	if !errors.Is(err, databaseErr) {
		t.Fatalf("expected database error, got %v", err)
	}
}

func TestHiringXPAwardError(t *testing.T) {
	awardErr := errors.New("XP ledger unavailable")

	service := NewHiringXPMilestoneService(
		&mockHiringXPCounter{
			totalHires:     1,
			candidateHires: 1,
		},
		&mockHiringXPAwarder{
			err: awardErr,
		},
	)

	err := service.Reconcile(
		context.Background(),
		7,
		80,
	)

	if !errors.Is(err, awardErr) {
		t.Fatalf("expected XP error, got %v", err)
	}
}
