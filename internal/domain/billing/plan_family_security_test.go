package billing

import (
	"errors"
	"testing"
)

type familySecurityFixture struct {
	role string
	plan string
}

func supportedFamilySecurityFixtures() []familySecurityFixture {
	return []familySecurityFixture{
		{"cleaner", "solo"},
		{"cleaner", "duo"},
		{"cleaner", "small_team"},
		{"client", "household"},
		{"company", "company"},
		{"recruiter", "recruiter"},
	}
}

func TestPlanFamilySecurityValidTransitions(t *testing.T) {
	for _, family := range supportedFamilySecurityFixtures() {
		t.Run(family.plan, func(t *testing.T) {
			err := validateSubscriptionFamilyChange(
				family.role,
				family.plan,
				family.role,
				family.plan,
			)

			if err != nil {
				t.Fatalf(
					"valid family rejected: %v",
					err,
				)
			}
		})
	}
}

func TestPlanFamilySecurityCleanerSeatEscalation(t *testing.T) {
	plans := []string{
		"solo",
		"duo",
		"small_team",
	}

	for _, current := range plans {
		for _, requested := range plans {
			if current == requested {
				continue
			}

			t.Run(current+"_to_"+requested, func(t *testing.T) {
				err := validateSubscriptionFamilyChange(
					"cleaner",
					current,
					"cleaner",
					requested,
				)

				if !errors.Is(
					err,
					ErrIncompatibleSubscriptionFamily,
				) {
					t.Fatalf(
						"unsafe cleaner family transition accepted: %v",
						err,
					)
				}
			})
		}
	}
}

func TestPlanFamilySecurityCrossRoleEscalation(t *testing.T) {
	families := supportedFamilySecurityFixtures()

	for _, current := range families {
		for _, requested := range families {
			if current.role == requested.role {
				continue
			}

			t.Run(
				current.plan+"_to_"+requested.plan,
				func(t *testing.T) {
					err := validateSubscriptionFamilyChange(
						current.role,
						current.plan,
						requested.role,
						requested.plan,
					)

					if !errors.Is(
						err,
						ErrIncompatibleSubscriptionFamily,
					) {
						t.Fatalf(
							"unsafe role transition accepted: %v",
							err,
						)
					}
				},
			)
		}
	}
}

func TestPlanFamilySecurityInvalidClassifications(t *testing.T) {
	invalid := []familySecurityFixture{
		{"", ""},
		{"cleaner", ""},
		{"", "solo"},
		{"admin", "solo"},
		{"cleaner", "company"},
		{"client", "solo"},
		{"company", "recruiter"},
		{"recruiter", "company"},
		{"cleaner", "unknown"},
		{"cleaner", "SOLO"},
		{"cleaner", " solo "},
		{"unknown", "household"},
	}

	for _, family := range invalid {
		t.Run(
			"requested_"+family.role+"_"+family.plan,
			func(t *testing.T) {
				err := validateSubscriptionFamilyChange(
					"cleaner",
					"solo",
					family.role,
					family.plan,
				)

				if !errors.Is(
					err,
					ErrIncompatibleSubscriptionFamily,
				) {
					t.Fatalf(
						"invalid requested family accepted: %v",
						err,
					)
				}
			},
		)

		t.Run(
			"current_"+family.role+"_"+family.plan,
			func(t *testing.T) {
				err := validateSubscriptionFamilyChange(
					family.role,
					family.plan,
					"cleaner",
					"solo",
				)

				if !errors.Is(
					err,
					ErrIncompatibleSubscriptionFamily,
				) {
					t.Fatalf(
						"invalid current family accepted: %v",
						err,
					)
				}
			},
		)
	}
}
