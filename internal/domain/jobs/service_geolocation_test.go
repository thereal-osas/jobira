package jobs

import (
	"context"
	"testing"

	"github.com/rodrigueghenda/jobira/internal/domain/geolocation"
)

type recordingGeoResolver struct {
	calls []string
}

func (r *recordingGeoResolver) Resolve(
	ctx context.Context,
	countryCode string,
	postalCode string,
) (*geolocation.Location, error) {
	r.calls = append(r.calls, postalCode)

	return &geolocation.Location{
		CountryCode: countryCode,
		PostalCode:  postalCode,
		Coordinates: geolocation.Coordinates{
			Latitude:  53.48,
			Longitude: -2.24,
		},
	}, nil
}

func TestResolveJobCoordinates_PostcodeInLocation(t *testing.T) {
	resolver := &recordingGeoResolver{}
	service := &Service{geoResolver: resolver}

	latitude, longitude := service.resolveJobCoordinates(
		context.Background(),
		"10 High Street, Manchester m1 1ae",
	)

	if latitude == nil || longitude == nil {
		t.Fatal("expected coordinates")
	}

	if len(resolver.calls) != 1 || resolver.calls[0] != "M1 1AE" {
		t.Fatalf("expected resolver called with M1 1AE, got %v", resolver.calls)
	}
}

func TestResolveJobCoordinates_FreeTextSkipsResolver(t *testing.T) {
	resolver := &recordingGeoResolver{}
	service := &Service{geoResolver: resolver}

	latitude, longitude := service.resolveJobCoordinates(
		context.Background(),
		"Manchester city centre",
	)

	if latitude != nil || longitude != nil {
		t.Fatal("expected no coordinates for free-text location")
	}

	if len(resolver.calls) != 0 {
		t.Fatalf("expected resolver not called, got %v", resolver.calls)
	}
}
