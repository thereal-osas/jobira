package auth

import (
	"errors"
	"testing"
)

func TestLegacyAccountFamilySelectionPolicy(t *testing.T) {
	cases := []struct {
		name      string
		role      string
		family    string
		status    string
		requested string
		want      error
	}{
		{"generic_solo", "user", "", "active", "solo", nil},
		{"generic_duo", "user", "", "active", "duo", nil},
		{"generic_team", "user", "", "active", "small_team", nil},
		{"generic_company", "user", "", "active", "company", nil},
		{"generic_recruiter", "user", "", "active", "recruiter", nil},
		{"generic_household", "user", "", "active", "household", nil},
		{"generic_business", "user", "", "active", "business_client", nil},
		{"cleaner_duo", "cleaner", "", "active", "duo", nil},
		{"client_business", "client", "", "active", "business_client", nil},
		{"company_company", "company", "", "active", "company", nil},
		{"recruiter_recruiter", "recruiter", "", "active", "recruiter", nil},
		{"cleaner_recruiter", "cleaner", "", "active", "recruiter", ErrAccountFamilyConflict},
		{"client_solo", "client", "", "active", "solo", ErrAccountFamilyConflict},
		{"company_business", "company", "", "active", "business_client", ErrAccountFamilyConflict},
		{"admin_solo", "admin", "", "active", "solo", ErrAccountFamilyConflict},
		{"admin_business", "admin", "", "active", "business_client", ErrAccountFamilyConflict},
		{"suspended", "user", "", "suspended", "solo", ErrAccountFamilyConflict},
		{"inactive", "user", "", "inactive", "solo", ErrAccountFamilyConflict},
		{"classified_switch", "cleaner", "solo", "active", "duo", ErrAccountFamilyConflict},
		{"classified_same", "cleaner", "solo", "active", "solo", ErrAccountFamilyConflict},
		{"classified_client", "client", "household", "active", "business_client", ErrAccountFamilyConflict},
		{"unknown_family", "user", "", "active", "unknown", ErrInvalidInput},
		{"blank_family", "user", "", "active", "", ErrInvalidInput},
		{"admin_family", "user", "", "active", "admin", ErrInvalidInput},
		{"unknown_role", "unknown", "", "active", "solo", ErrAccountFamilyConflict},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			user := &User{
				ID:            1,
				Role:          tc.role,
				AccountFamily: tc.family,
				AccountStatus: tc.status,
			}

			family, role, err :=
				validateLegacyFamilySelection(user, tc.requested)

			if !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}

			if tc.want == nil &&
				(family != tc.requested || role == "") {
				t.Fatal("invalid resolved account identity")
			}
		})
	}
}

func TestLegacyAccountFamilySelectionMissingIdentity(t *testing.T) {
	for _, user := range []*User{
		nil,
		&User{
			Role:          "user",
			AccountStatus: "active",
		},
	} {
		_, _, err := validateLegacyFamilySelection(user, "solo")

		if !errors.Is(err, ErrAccountFamilyConflict) {
			t.Fatalf("unexpected error: %v", err)
		}
	}
}
