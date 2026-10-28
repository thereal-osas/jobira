package geolocation

import "regexp"

var (
	ukFullPostcodePattern = regexp.MustCompile(
		`\b([A-Z]{1,2}[0-9][A-Z0-9]?)\s*([0-9][A-Z]{2})\b`,
	)
	ukOutwardCodePattern = regexp.MustCompile(
		`^[A-Z]{1,2}[0-9][A-Z0-9]?$`,
	)
)

// ExtractUKPostcode finds a UK postcode in free-text location input.
// A full postcode may appear anywhere in the text ("10 High St, M1 1AE").
// An outward code alone ("M1") is accepted only when it is the whole input,
// to avoid matching unrelated tokens in an address.
func ExtractUKPostcode(location string) (string, bool) {
	normalized := NormalizePostalCode(location)
	if normalized == "" {
		return "", false
	}

	if match := ukFullPostcodePattern.FindStringSubmatch(normalized); match != nil {
		return match[1] + " " + match[2], true
	}

	if ukOutwardCodePattern.MatchString(normalized) {
		return normalized, true
	}

	return "", false
}
