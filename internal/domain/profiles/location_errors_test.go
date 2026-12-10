package profiles

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rodrigueghenda/jobira/internal/domain/geolocation"
)

func TestWriteLocationError(t *testing.T) {
	for _, err := range []error{
		geolocation.ErrUnsupportedCountry,
		fmt.Errorf("resolve: %w", geolocation.ErrInvalidPostalCode),
		geolocation.ErrLocationNotFound,
	} {
		rec := httptest.NewRecorder()
		if !writeLocationError(rec, err) || rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for %v, got %d", err, rec.Code)
		}
	}

	if writeLocationError(httptest.NewRecorder(), errors.New("database down")) {
		t.Fatal("expected other errors to be left alone")
	}
}
