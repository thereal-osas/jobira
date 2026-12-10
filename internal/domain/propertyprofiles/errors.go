package propertyprofiles

import "errors"

var (
	ErrInvalidInput     = errors.New("invalid property input")
	ErrPropertyNotFound = errors.New("property not found")
	ErrForbidden        = errors.New("property access forbidden")
	ErrPropertyInactive = errors.New("property is inactive")
	ErrCompanyNotFound  = errors.New("company not found")
)
