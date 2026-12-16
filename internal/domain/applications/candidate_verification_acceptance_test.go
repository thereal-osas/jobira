package applications

import (
	"context"
	"errors"
	"testing"
)

type candidateVerificationChecker struct {
	calls   map[uint]int
	failure error
}

func (c *candidateVerificationChecker) HasCurrentVerification(
	ctx context.Context,
	userID uint,
	verificationType string,
) (bool, error) {
	c.calls[userID]++

	if verificationType != "right_to_work" {
		return false, errors.New("unexpected verification type")
	}

	if c.failure != nil {
		return false, c.failure
	}

	return userID == 20, nil
}

func TestCandidateVerificationVisibility(t *testing.T) {
	cases := []struct {
		name       string
		actor      uint
		role       string
		configured bool
		failure    bool
		denied     bool
	}{
		{"owner_visibility", 50, "client", true, false, false},
		{"admin_visibility", 99, "admin", true, false, false},
		{"foreign_customer_denied", 51, "client", true, false, true},
		{"foreign_cleaner_denied", 21, "cleaner", true, false, true},
		{"verification_failure", 50, "client", true, true, true},
		{"unconfigured_checker", 50, "client", false, false, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reads := 0

			repo := &MockRepository{
				GetJobClientIDFunc: func(
					ctx context.Context, jobID uint,
				) (uint, error) {
					return 50, nil
				},
				ListByJobIDFunc: func(
					ctx context.Context, jobID uint,
				) ([]Application, error) {
					reads++
					return []Application{
						{ID: 1, JobID: 10, CleanerID: 20},
						{ID: 2, JobID: 10, CleanerID: 21},
						{ID: 3, JobID: 10, CleanerID: 20},
					}, nil
				},
			}

			checker := &candidateVerificationChecker{
				calls: make(map[uint]int),
			}

			if tc.failure {
				checker.failure = errors.New("verification unavailable")
			}

			service := NewService(repo, nil, nil, nil, nil, nil)

			if tc.configured {
				service.ConfigureRightToWork(checker, false)
			}

			result, err := service.ListByJobID(
				context.Background(),
				10,
				tc.actor,
				tc.role,
			)

			if tc.denied {
				if err == nil || len(result) != 0 {
					t.Fatalf("expected denial, got %v", err)
				}

				if !tc.failure && (reads != 0 || len(checker.calls) != 0) {
					t.Fatal("unauthorized candidate data accessed")
				}

				return
			}

			if err != nil || len(result) != 3 {
				t.Fatalf("candidate retrieval failed: %v", err)
			}

			if !tc.configured {
				for _, application := range result {
					if application.RightToWorkVerified != nil {
						t.Fatal("unconfigured verification asserted")
					}
				}
				return
			}

			for _, application := range result {
				expected := application.CleanerID == 20

				if application.RightToWorkVerified == nil ||
					*application.RightToWorkVerified != expected {
					t.Fatalf(
						"incorrect candidate verification: %d",
						application.CleanerID,
					)
				}
			}

			if checker.calls[20] != 1 || checker.calls[21] != 1 {
				t.Fatalf("unexpected verification calls: %v", checker.calls)
			}
		})
	}
}
