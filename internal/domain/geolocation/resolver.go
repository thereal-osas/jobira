package geolocation

import (
	"context"
	"errors"
	"strings"
)

var (
	ErrInvalidPostalCode  = errors.New("invalid postal code")
	ErrUnsupportedCountry = errors.New("unsupported country")
	ErrLocationNotFound   = errors.New("location not found")
)

type Location struct {
	CountryCode string      `json:"country_code"`
	PostalCode  string      `json:"postal_code"`
	City        string      `json:"city,omitempty"`
	Coordinates Coordinates `json:"coordinates"`
}

type Resolver interface {
	Resolve(
		ctx context.Context,
		countryCode string,
		postalCode string,
	) (*Location, error)
}

func NormalizeCountryCode(countryCode string) string {
	code := strings.ToUpper(strings.TrimSpace(countryCode))

	if code == "UK" {
		return "GB"
	}

	return code
}

func NormalizePostalCode(postalCode string) string {
	return strings.ToUpper(
		strings.Join(strings.Fields(postalCode), " "),
	)
}

func ValidateLocationInput(
	countryCode string,
	postalCode string,
) error {
	countryCode = NormalizeCountryCode(countryCode)
	postalCode = NormalizePostalCode(postalCode)

	if len(countryCode) != 2 {
		return ErrUnsupportedCountry
	}

	if postalCode == "" {
		return ErrInvalidPostalCode
	}

	return nil
}
