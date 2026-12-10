package propertyprofiles

import (
	"context"
	"errors"
	"testing"
)

type propertyPurposeTestRepository struct {
	Repository
	family string
	err    error
	calls  int
}

func (r *propertyPurposeTestRepository) ResolvePropertyFamily(
	ctx context.Context,
	requesterID uint,
	companyID *uint,
) (string, error) {
	r.calls++
	return r.family, r.err
}

func TestPropertyAuthorizationIdentityMatrix(t *testing.T) {
	roles := []string{
		"client", "company", "cleaner",
		"recruiter", "admin", "user",
	}

	families := []string{
		"household", "business_client",
		"company", "solo", "duo",
		"small_team", "recruiter", "",
	}

	statuses := []string{
		"active", "suspended",
	}

	scopes := []bool{false, true}

	for _, role := range roles {
		for _, family := range families {
			for _, status := range statuses {
				for _, scoped := range scopes {
					scope := "personal"
					if scoped {
						scope = "company"
					}

					t.Run(
						role+"/"+family+"/"+status+"/"+scope,
						func(t *testing.T) {
							allowed := status == "active" &&
								((role == "company" &&
									family == "company") ||
									(!scoped &&
										role == "client" &&
										(family == "household" ||
											family == "business_client")))

							got := validPropertyIdentity(
								role, family, status, scoped,
							)

							if got != allowed {
								t.Fatalf(
									"got=%v want=%v",
									got, allowed,
								)
							}
						},
					)
				}
			}
		}
	}
}

func TestPropertyAuthorizationFamilyMatrix(t *testing.T) {
	families := []string{
		"household", "business_client",
		"company", "solo", "duo",
		"small_team", "recruiter", "",
		"unknown",
	}

	purposes := []string{
		"personal_cleaning",
		"rental_cleaning",
		"airbnb_cleaning",
		"commercial_cleaning",
		"recruitment",
		"",
	}

	for _, family := range families {
		for _, purpose := range purposes {
			t.Run(family+"/"+purpose, func(t *testing.T) {
				repo := &propertyPurposeTestRepository{
					family: family,
				}

				service := NewService(repo)

				err := service.authorizePropertyPurpose(
					context.Background(),
					1, nil, purpose, "house",
				)

				if purpose == "" || purpose == "recruitment" {
					if !errors.Is(err, ErrInvalidInput) {
						t.Fatalf("expected invalid input: %v", err)
					}

					if repo.calls != 0 {
						t.Fatal("invalid purpose reached database")
					}

					return
				}

				allowed := family == "company" ||
					family == "business_client" ||
					(family == "household" &&
						purpose == "personal_cleaning")

				if allowed && err != nil {
					t.Fatalf("expected success: %v", err)
				}

				if !allowed && !errors.Is(err, ErrForbidden) {
					t.Fatalf("expected forbidden: %v", err)
				}

				if repo.calls != 1 {
					t.Fatal("identity lookup count differs")
				}
			})
		}
	}
}

func TestPropertyAuthorizationMutationMatrix(t *testing.T) {
	purposes := []string{
		"",
		"personal_cleaning",
		"rental_cleaning",
		"airbnb_cleaning",
		"commercial_cleaning",
	}

	for _, existing := range purposes {
		for _, requested := range purposes {
			t.Run(existing+"/"+requested, func(t *testing.T) {
				err := validatePropertyPurposeMutation(
					existing, requested,
				)

				allowed := existing == "" ||
					requested == "" ||
					existing == requested

				if allowed && err != nil {
					t.Fatalf("expected success: %v", err)
				}

				if !allowed && !errors.Is(err, ErrForbidden) {
					t.Fatalf("expected forbidden: %v", err)
				}
			})
		}
	}
}

func TestPropertyAuthorizationFailures(t *testing.T) {
	t.Run("database_error", func(t *testing.T) {
		expected := errors.New("database unavailable")

		repo := &propertyPurposeTestRepository{
			err: expected,
		}

		err := NewService(repo).authorizePropertyPurpose(
			context.Background(), 1, nil,
			"personal_cleaning", "house",
		)

		if !errors.Is(err, expected) {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("cancelled_context", func(t *testing.T) {
		ctx, cancel := context.WithCancel(
			context.Background(),
		)
		cancel()

		repo := &propertyPurposeTestRepository{}

		err := NewService(repo).authorizePropertyPurpose(
			ctx, 1, nil, "personal_cleaning", "house",
		)

		if !errors.Is(err, context.Canceled) ||
			repo.calls != 0 {
			t.Fatalf("unexpected result: %v", err)
		}
	})

	t.Run("zero_requester", func(t *testing.T) {
		repo := &propertyPurposeTestRepository{}

		err := NewService(repo).authorizePropertyPurpose(
			context.Background(), 0, nil,
			"personal_cleaning", "house",
		)

		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("unexpected result: %v", err)
		}
	})

	t.Run("missing_resolver", func(t *testing.T) {
		service := NewService(nil)

		err := service.authorizePropertyPurpose(
			context.Background(), 1, nil,
			"personal_cleaning", "house",
		)

		if !errors.Is(err, ErrForbidden) {
			t.Fatalf("unexpected result: %v", err)
		}
	})
}
