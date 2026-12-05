package jobs

import (
	"context"
	"github.com/rodrigueghenda/jobira/internal/domain/propertyprofiles"
	"testing"
)

func TestServicePropertyLifecyclePreservation(t *testing.T) {
	propertyID := uint(10)

	operations := []struct {
		name    string
		initial string
		target  string
		publish bool
	}{
		{
			name:    "pause open job",
			initial: "open",
			target:  "paused",
		},
		{
			name:    "resume paused job",
			initial: "paused",
			target:  "open",
		},
		{
			name:    "close open job",
			initial: "open",
			target:  "closed",
		},
		{
			name:    "close paused job",
			initial: "paused",
			target:  "closed",
		},
		{
			name:    "publish paid job",
			initial: StatusPendingPayment,
			target:  StatusOpen,
			publish: true,
		},
	}

	properties := []struct {
		name string
		id   *uint
	}{
		{
			name: "with property",
			id:   &propertyID,
		},
		{
			name: "without property",
		},
	}

	for _, operation := range operations {
		for _, property := range properties {
			t.Run(operation.name+"/"+property.name, func(t *testing.T) {
				existing := &Job{
					ID:          12,
					ClientID:    5,
					PropertyID:  property.id,
					Title:       "Cleaner needed",
					Description: "Domestic cleaning",
					Location:    "London",
					JobPurpose:  "personal_cleaning",
					JobType:     "domestic",
					ListingType: "shift",
					Budget:      100,
					Status:      operation.initial,
				}

				reads := 0
				updates := 0

				repo := &MockRepository{
					GetByIDFunc: func(
						ctx context.Context,
						id uint,
					) (*Job, error) {
						reads++

						if id != existing.ID {
							t.Fatalf("unexpected job ID: %d", id)
						}

						return existing, nil
					},
					UpdateFunc: func(
						ctx context.Context,
						job *Job,
					) error {
						updates++

						if job.Status != operation.target {
							t.Fatalf(
								"expected status %q, got %q",
								operation.target,
								job.Status,
							)
						}

						if !sameOptionalUint(job.PropertyID, property.id) {
							t.Fatal("lifecycle operation changed property ID")
						}

						if job.propertyIDChanged {
							t.Fatal("lifecycle operation must not write property ID")
						}

						return nil
					},
				}

				service := NewService(repo, nil, nil)

				authorizer := &retryPropertyAuthorizer{
					property: &propertyprofiles.Property{
						ID:              propertyID,
						IsActive:        true,
						PropertyPurpose: "personal_cleaning",
						PropertyType:    "house",
					},
				}
				service.SetPropertyAuthorizer(authorizer)

				var result *Job
				var err error

				if operation.publish {
					result, err = service.PublishPaidJob(
						context.Background(),
						existing.ID,
					)
				} else {
					result, err = service.ChangeStatus(
						context.Background(),
						existing.ID,
						existing.ClientID,
						"user",
						operation.target,
					)
				}

				if err != nil {
					t.Fatalf("unexpected lifecycle error: %v", err)
				}

				if result == nil {
					t.Fatal("expected updated job")
				}

				if result.Status != operation.target {
					t.Fatalf("unexpected returned status: %q", result.Status)
				}

				if !sameOptionalUint(result.PropertyID, property.id) {
					t.Fatal("returned property association changed")
				}

				if result.propertyIDChanged {
					t.Fatal("unexpected property change flag")
				}

				wantCalls := 0
				if !operation.publish && operation.target == StatusOpen && property.id != nil {
					wantCalls = 2
				}
				if authorizer.calls != wantCalls {
					t.Fatalf("expected %d property checks, got %d", wantCalls, authorizer.calls)
				}

				if reads != 1 {
					t.Fatalf("expected one read, got %d", reads)
				}

				if updates != 1 {
					t.Fatalf("expected one update, got %d", updates)
				}
			})
		}
	}
}
