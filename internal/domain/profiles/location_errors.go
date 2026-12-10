package profiles

import (
	"errors"
	"net/http"

	"github.com/rodrigueghenda/jobira/internal/domain/geolocation"
	"github.com/rodrigueghenda/jobira/internal/transport/http/response"
)

// writeLocationError answers 400 for location input the person can fix,
// instead of letting it fall through to a 500. It reports whether it wrote.
func writeLocationError(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, geolocation.ErrUnsupportedCountry):
		response.Error(w, http.StatusBadRequest, "country must be a two-letter code, e.g. UK")
	case errors.Is(err, geolocation.ErrInvalidPostalCode):
		response.Error(w, http.StatusBadRequest, "enter a valid postcode area, e.g. M1")
	case errors.Is(err, geolocation.ErrLocationNotFound):
		response.Error(w, http.StatusBadRequest, "we couldn't find that postcode area")
	default:
		return false
	}

	return true
}
