package billing

import "strings"

// Discounts must be authorized by the backend.
// Client-supplied codes cannot directly determine billing prices.
func validateCommercialCheckoutPromoCode(code string) error {
	if strings.TrimSpace(code) != "" {
		return ErrInvalidInput
	}

	return nil
}
