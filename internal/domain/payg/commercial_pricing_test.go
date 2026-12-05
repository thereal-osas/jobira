package payg

import (
	"context"
	"testing"

	"github.com/rodrigueghenda/jobira/internal/domain/jobs"
)

func TestCommercialPostingCatalogue(t *testing.T) {
	cases := []struct {
		category string
		amount   int
	}{
		{JobTypeDomestic, 299},
		{JobTypeDeepClean, 399},
		{JobTypeEndOfTenancy, 499},
		{JobTypeAirbnb, 499},
		{JobTypeCommercial, 699},
		{JobTypeRecruitment, 899},
	}

	service := NewService()

	for _, tc := range cases {
		t.Run(tc.category, func(t *testing.T) {
			fee, err := service.GetPostingFee(
				context.Background(),
				tc.category,
			)

			if err != nil {
				t.Fatal(err)
			}

			if fee.AmountPence != tc.amount ||
				fee.Currency != "gbp" ||
				fee.JobType != tc.category {
				t.Fatalf("incorrect fee: %+v", fee)
			}
		})
	}
}

func TestCommercialRecruitmentPricing(t *testing.T) {
	cases := []struct {
		name    string
		base    int
		purpose string
		listing string
		want    int
	}{
		{"domestic_shift", 299, "personal_cleaning", "shift", 299},
		{"deep_clean_shift", 399, "personal_cleaning", "shift", 399},
		{"commercial_shift", 699, "commercial_cleaning", "shift", 699},
		{"airbnb_shift", 499, "airbnb_cleaning", "shift", 499},
		{"rental_shift", 499, "rental_cleaning", "shift", 499},
		{"recruitment_domestic", 299, "recruitment", "job", 899},
		{"recruitment_commercial", 699, "recruitment", "job", 899},
		{"recruitment_deep_clean", 399, "recruitment", "job", 899},
		{"recruitment_airbnb", 499, "recruitment", "job", 899},
		{"normalised_recruitment", 299, " RECRUITMENT ", " JOB ", 899},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := commercialPostingAmount(
				tc.base,
				tc.purpose,
				tc.listing,
			)

			if got != tc.want {
				t.Fatalf("want %d, got %d", tc.want, got)
			}
		})
	}
}

func TestCommercialRecruitmentPaymentCreation(t *testing.T) {
	cases := []struct {
		name     string
		family   string
		category string
	}{
		{"company_domestic", "company", JobTypeDomestic},
		{"company_commercial", "company", JobTypeCommercial},
		{"agency_domestic", "recruiter", JobTypeDomestic},
		{"agency_commercial", "recruiter", JobTypeCommercial},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &mockPaygRepository{}

			service := NewService()
			service.repo = repo

			service.jobService = jobs.NewService(
				&mockJobsRepository{
					family: tc.family,
					job: &jobs.Job{
						ID:          25,
						ClientID:    7,
						JobType:     tc.category,
						ListingType: "job",
						JobPurpose:  "recruitment",
						Status:      jobs.StatusPendingPayment,
					},
				},
				nil,
				nil,
			)

			payment, err := service.CreatePayment(
				context.Background(),
				25,
				7,
				tc.category,
			)

			if err != nil {
				t.Fatal(err)
			}

			if payment.AmountPence != 899 ||
				payment.Currency != "gbp" ||
				payment.JobType != tc.category {
				t.Fatalf("incorrect recruitment payment: %+v", payment)
			}
		})
	}
}
