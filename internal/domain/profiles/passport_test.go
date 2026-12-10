package profiles

import (
	"strings"
	"testing"
)

func TestPassportValidation(t *testing.T) {
	start := "2020-01-01"
	end := "2024-01-01"
	invalidEnd := "2019-01-01"
	future := "2099-01-01"

	cases := []struct {
		name  string
		req   PassportEntryRequest
		valid bool
	}{
		{"employment", PassportEntryRequest{
			EntryType: "employment", Title: "Cleaner",
			StartedOn: &start, EndedOn: &end,
		}, true},
		{"skill", PassportEntryRequest{
			EntryType: "skill", Title: "Deep cleaning",
		}, true},
		{"qualification", PassportEntryRequest{
			EntryType: "qualification", Title: "COSHH training",
		}, true},
		{"current_employment", PassportEntryRequest{
			EntryType: "employment", Title: "Cleaner",
			StartedOn: &start, IsCurrent: true,
		}, true},
		{"invalid_type", PassportEntryRequest{
			EntryType: "verified_dbs", Title: "DBS",
		}, false},
		{"empty_title", PassportEntryRequest{
			EntryType: "skill", Title: " ",
		}, false},
		{"oversized_title", PassportEntryRequest{
			EntryType: "skill", Title: strings.Repeat("x", 151),
		}, false},
		{"invalid_dates", PassportEntryRequest{
			EntryType: "employment", Title: "Cleaner",
			StartedOn: &start, EndedOn: &invalidEnd,
		}, false},
		{"current_with_end", PassportEntryRequest{
			EntryType: "employment", Title: "Cleaner",
			StartedOn: &start, EndedOn: &end, IsCurrent: true,
		}, false},
		{"future_employment", PassportEntryRequest{
			EntryType: "employment", Title: "Cleaner",
			StartedOn: &future,
		}, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.req.Validate()
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%v, error=%v", tc.valid, err)
			}
		})
	}
}
