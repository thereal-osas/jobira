package jobs

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/rodrigueghenda/jobira/internal/domain/commercialpolicy"
)

func TestLiveIndependentPaymentCategorySecurity(t *testing.T) {
	cases := []struct {
		name     string
		status   string
		payment  string
		category string
		allowed  bool
	}{
		{"pending_without_payment", StatusPendingPayment, "", "deep_clean", false},
		{"pending_with_pending_payment", StatusPendingPayment, "pending", "deep_clean", false},
		{"pending_with_paid_payment", StatusPendingPayment, "paid", "deep_clean", false},
		{"open_with_pending_payment", StatusOpen, "pending", "deep_clean", false},
		{"open_with_paid_payment", StatusOpen, "paid", "deep_clean", false},
		{"open_with_failed_payment", StatusOpen, "failed", "deep_clean", true},
		{"open_without_payment", StatusOpen, "", "deep_clean", true},
		{"paused_with_paid_payment", "paused", "paid", "deep_clean", false},
		{"paused_without_payment", "paused", "", "deep_clean", true},
		{"paid_same_category_content_update", StatusOpen, "paid", "domestic", true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := newLivePublicationRepository(t)
			ctx := legacyMutationContext()

			seedLivePublicationJob(t, repo, tc.status)

			if tc.payment != "" {
				seedLivePublicationPayment(
					t, repo, 7, "domestic", tc.payment,
				)
			}

			original, err := repo.GetByID(
				context.Background(), 42,
			)
			if err != nil {
				t.Fatal(err)
			}

			if !commercialpolicy.ValidateJobClassification(
				"household",
				commercialpolicy.JobPurpose(original.JobPurpose),
				original.ListingType,
				tc.category,
				"",
			) {
				t.Fatal("candidate must independently satisfy account policy")
			}

			var beforePayment string

			err = repo.db.QueryRow(`
                SELECT COALESCE(
                    jsonb_agg(to_jsonb(p) ORDER BY p.id)::text,
                    '[]'
                )
                FROM job_posting_payments p
                WHERE job_id = 42
            `).Scan(&beforePayment)

			if err != nil {
				t.Fatal(err)
			}

			candidate := *original
			candidate.JobType = tc.category
			candidate.Title = "Category security update"

			err = repo.UpdateProtected(
				ctx,
				&candidate,
				original.Status,
				original.UpdatedAt,
			)

			if tc.allowed {
				if err != nil {
					t.Fatalf("authorized update rejected: %v", err)
				}
			} else {
				if !errors.Is(err, ErrConcurrentJobUpdate) {
					t.Fatalf(
						"expected independent payment conflict; got %v",
						err,
					)
				}
			}

			stored, err := repo.GetByID(
				context.Background(), 42,
			)
			if err != nil {
				t.Fatal(err)
			}

			if tc.allowed {
				expected := *original
				expected.JobType = tc.category
				expected.Title = candidate.Title
				expected.UpdatedAt = stored.UpdatedAt

				if !stored.UpdatedAt.After(original.UpdatedAt) {
					t.Fatal("successful update did not advance version")
				}

				if !reflect.DeepEqual(&expected, stored) {
					t.Fatalf("unexpected persisted change: %+v", stored)
				}

				t.Log("AUTHORIZED CATEGORY OR CONTENT UPDATE VERIFIED")
			} else {
				if !reflect.DeepEqual(original, stored) {
					t.Fatalf("rejected update modified persisted job: %+v", stored)
				}

				if !candidate.UpdatedAt.Equal(original.UpdatedAt) {
					t.Fatal("rejected update modified candidate version")
				}

				t.Log("INDEPENDENT PAYMENT CATEGORY LOCK VERIFIED")
			}

			var afterPayment string

			err = repo.db.QueryRow(`
                SELECT COALESCE(
                    jsonb_agg(to_jsonb(p) ORDER BY p.id)::text,
                    '[]'
                )
                FROM job_posting_payments p
                WHERE job_id = 42
            `).Scan(&afterPayment)

			if err != nil {
				t.Fatal(err)
			}

			if beforePayment != afterPayment {
				t.Fatal("job update modified payment evidence")
			}

			assertLivePublicationState(
				t, repo, tc.status, 0, 0,
			)

			t.Log("PAYMENT EVIDENCE AND USAGE COUNTERS UNCHANGED")
		})
	}
}
