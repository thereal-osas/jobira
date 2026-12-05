package jobs

import (
	"context"
	"errors"
	"testing"
)

func TestPaidPurposeAuthorizationIdentityMatrix(t *testing.T) {
	roles := []string{
		"client", "company", "recruiter",
		"cleaner", "admin", "user",
	}

	families := []string{
		"household", "business_client",
		"company", "recruiter",
		"solo", "duo", "small_team", "",
	}

	statuses := []string{"active", "suspended"}

	for _, role := range roles {
		for _, family := range families {
			for _, status := range statuses {
				for _, scoped := range []bool{false, true} {
					scope := "personal"

					if scoped {
						scope = "company"
					}

					name := role + "/" + family + "/" +
						status + "/" + scope

					t.Run(name, func(t *testing.T) {
						expected := false

						if status == "active" {
							switch {
							case role == "company" &&
								family == "company":
								expected = true

							case role == "recruiter" &&
								family == "recruiter":
								expected = true

							case !scoped &&
								role == "client" &&
								(family == "household" ||
									family == "business_client"):
								expected = true
							}
						}

						actual := validPaidPublishingIdentity(
							role, family, status, scoped,
						)

						if actual != expected {
							t.Fatalf(
								"expected %v, got %v",
								expected, actual,
							)
						}
					})
				}
			}
		}
	}
}

func TestPaidPurposeAuthorizationInvalidInputs(t *testing.T) {
	t.Run("nil_context", func(t *testing.T) {
		err := authorizePaidPublicationPurpose(
			nil, nil, &Job{},
		)

		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("nil_transaction", func(t *testing.T) {
		err := authorizePaidPublicationPurpose(
			context.Background(), nil,
			&Job{ID: 1, ClientID: 1},
		)

		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("nil_job", func(t *testing.T) {
		err := authorizePaidPublicationPurpose(
			context.Background(), nil, nil,
		)

		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("unexpected error: %v", err)
		}
	})
}
