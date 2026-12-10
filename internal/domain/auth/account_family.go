package auth

import (
	"strings"

	"github.com/rodrigueghenda/jobira/internal/domain/commercialpolicy"
)

func resolveRegistrationFamily(
	requested string,
) (string, string, error) {
	requested = strings.TrimSpace(requested)

	if requested == "" {
		return "", "user", nil
	}

	family := commercialpolicy.Family(requested)

	if !commercialpolicy.ValidFamily(family) {
		return "", "", ErrInvalidInput
	}

	role := commercialpolicy.RoleType(family)

	if role == "" || role == "admin" {
		return "", "", ErrInvalidInput
	}

	return string(family), role, nil
}
