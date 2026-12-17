package geolocation

import (
	"math"
	"strings"
)

// PublicArea reduces an address to what anyone may see: the postcode area
// ("Flat 2, 10 High Street, M1 1AE" becomes "M1"). Without a postcode it keeps
// the last part of the address, minus anything with a number in it.
func PublicArea(location string) string {
	if postcode, ok := ExtractUKPostcode(location); ok {
		return strings.Fields(postcode)[0]
	}

	parts := strings.Split(strings.ReplaceAll(location, "\n", ","), ",")
	for i := len(parts) - 1; i >= 0; i-- {
		var words []string
		for _, word := range strings.Fields(parts[i]) {
			if !strings.ContainsAny(word, "0123456789") {
				words = append(words, word)
			}
		}

		if len(words) > 0 {
			return strings.Join(words, " ")
		}
	}

	return ""
}

// PublicPlace is for text that is usually just a town but may hold an address:
// "Leeds, UK" is kept as it is, "10 High Street, Leeds" becomes "Leeds".
func PublicPlace(location string) string {
	if !strings.ContainsAny(location, "0123456789") {
		return location
	}

	return PublicArea(location)
}

// PublicCoordinate rounds a map coordinate to roughly a kilometre.
func PublicCoordinate(value *float64) *float64 {
	if value == nil {
		return nil
	}

	rounded := math.Round(*value*100) / 100
	return &rounded
}
