package verifications

import (
	"context"
	"errors"
	"testing"

	reputationdomain "github.com/rodrigueghenda/jobira/internal/domain/reputation"
)

func TestVerificationXP_CleanerEligibility(t *testing.T) {
	tests := []struct {
		name      string
		role      string
		lookupErr error
		wantCalls int
	}{
		{"cleaner", "cleaner", nil, 1},
		{"client", "client", nil, 0},
		{"company", "company", nil, 0},
		{"recruiter", "recruiter", nil, 0},
		{"admin", "admin", nil, 0},
		{"unknown role", "", nil, 0},
		{
			"lookup failure",
			"",
			errors.New("user database unavailable"),
			0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			awarder := &mockVerificationXPAwarder{}
			service := &Service{}

			service.SetXPMilestoneAwarder(awarder)
			service.SetXPUserLookup(
				&mockVerificationXPUserLookup{
					role: tt.role,
					err:  tt.lookupErr,
				},
			)

			service.awardVerificationMilestone(
				context.Background(),
				&VerificationRequest{
					ID:               10,
					UserID:           42,
					VerificationType: VerificationTypeID,
					Status:           StatusApproved,
				},
			)

			if awarder.calls != tt.wantCalls {
				t.Fatalf(
					"role %q: expected %d XP calls, got %d",
					tt.role,
					tt.wantCalls,
					awarder.calls,
				)
			}

			if tt.wantCalls == 1 &&
				awarder.event != reputationdomain.XPIdentityVerified {
				t.Fatalf(
					"unexpected XP event: %s",
					awarder.event,
				)
			}
		})
	}
}
