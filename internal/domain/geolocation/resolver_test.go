package geolocation

import (
	"errors"
	"testing"
)

func TestNormalizeCountryCode(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"UK", "GB"},
		{" uk ", "GB"},
		{"gb", "GB"},
		{"fr", "FR"},
		{"es", "ES"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := NormalizeCountryCode(tt.input)

			if got != tt.expected {
				t.Fatalf(
					"expected %q, got %q",
					tt.expected,
					got,
				)
			}
		})
	}
}

func TestNormalizePostalCode(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{" e14 5ab ", "E14 5AB"},
		{"m1 1ae", "M1 1AE"},
		{"75015", "75015"},
		{"28013", "28013"},
		{"  E14   5AB  ", "E14 5AB"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := NormalizePostalCode(tt.input)

			if got != tt.expected {
				t.Fatalf(
					"expected %q, got %q",
					tt.expected,
					got,
				)
			}
		})
	}
}

func TestValidateLocationInput(t *testing.T) {
	tests := []struct {
		name        string
		countryCode string
		postalCode  string
		expectedErr error
	}{
		{"UK postcode", "GB", "E14 5AB", nil},
		{"France postcode", "FR", "75015", nil},
		{"Spain postcode", "ES", "28013", nil},
		{"missing postcode", "GB", "", ErrInvalidPostalCode},
		{"missing country", "", "E14 5AB", ErrUnsupportedCountry},
		{"invalid country length", "GBR", "E14 5AB", ErrUnsupportedCountry},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateLocationInput(
				tt.countryCode,
				tt.postalCode,
			)

			if !errors.Is(err, tt.expectedErr) {
				t.Fatalf(
					"expected error %v, got %v",
					tt.expectedErr,
					err,
				)
			}
		})
	}
}
