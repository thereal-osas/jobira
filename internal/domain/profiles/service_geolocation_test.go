package profiles

import (
	"context"
	"errors"
	"testing"

	"github.com/rodrigueghenda/jobira/internal/domain/geolocation"
)

type mockLocationResolver struct {
	location *geolocation.Location
	err      error
	calls    int
}

func (m *mockLocationResolver) Resolve(
	ctx context.Context,
	countryCode string,
	postalCode string,
) (*geolocation.Location, error) {
	m.calls++

	if m.err != nil {
		return nil, m.err
	}

	return m.location, nil
}

func newManchesterLocation() *geolocation.Location {
	return &geolocation.Location{
		CountryCode: "GB",
		PostalCode:  "M1 1AE",
		City:        "Manchester",
		Coordinates: geolocation.Coordinates{
			Latitude:  53.4808,
			Longitude: -2.2426,
		},
	}
}

func TestService_Create_ResolvesCoordinates(t *testing.T) {
	repo := &MockRepository{}

	resolver := &mockLocationResolver{
		location: newManchesterLocation(),
	}

	service := NewService(repo)
	service.SetLocationResolver(resolver)

	req := CreateProfileRequest{
		Bio:             "Professional cleaner",
		Location:        "Manchester",
		Country:         "UK",
		City:            "Manchester",
		Region:          "Greater Manchester",
		PostcodeArea:    "M1 1AE",
		ServicesOffered: "domestic",
	}

	_, err := service.Create(
		context.Background(),
		10,
		req,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if resolver.calls != 1 {
		t.Fatalf(
			"expected one resolver call, got %d",
			resolver.calls,
		)
	}

	if repo.createdProfile == nil {
		t.Fatal("expected profile to be created")
	}

	if repo.createdProfile.Latitude == nil ||
		repo.createdProfile.Longitude == nil {
		t.Fatal("expected coordinates to be populated")
	}

	if *repo.createdProfile.Latitude != 53.4808 {
		t.Errorf("unexpected latitude")
	}

	if *repo.createdProfile.Longitude != -2.2426 {
		t.Errorf("unexpected longitude")
	}
}

func TestService_Create_ResolverFailure(t *testing.T) {
	repo := &MockRepository{}

	resolver := &mockLocationResolver{
		err: geolocation.ErrLocationNotFound,
	}

	service := NewService(repo)
	service.SetLocationResolver(resolver)

	req := CreateProfileRequest{
		Bio:             "Professional cleaner",
		Location:        "Manchester",
		Country:         "UK",
		City:            "Manchester",
		Region:          "Greater Manchester",
		PostcodeArea:    "INVALID",
		ServicesOffered: "domestic",
	}

	_, err := service.Create(
		context.Background(),
		10,
		req,
	)

	if !errors.Is(err, geolocation.ErrLocationNotFound) {
		t.Fatalf(
			"expected ErrLocationNotFound, got %v",
			err,
		)
	}

	if repo.createdProfile != nil {
		t.Fatal("profile should not be created after resolver failure")
	}
}

func TestService_Update_ResolvesChangedLocation(t *testing.T) {
	oldLatitude := 51.5074
	oldLongitude := -0.0194

	repo := &MockRepository{
		profile: &CleanerProfile{
			UserID:       10,
			Bio:          "Professional cleaner",
			Location:     "London",
			Country:      "UK",
			City:         "London",
			Region:       "Greater London",
			PostcodeArea: "E14 5AB",
			Latitude:     &oldLatitude,
			Longitude:    &oldLongitude,
		},
	}

	resolver := &mockLocationResolver{
		location: newManchesterLocation(),
	}

	service := NewService(repo)
	service.SetLocationResolver(resolver)

	req := UpdateProfileRequest{
		Bio:             "Professional cleaner",
		Location:        "Manchester",
		Country:         "UK",
		City:            "Manchester",
		Region:          "Greater Manchester",
		PostcodeArea:    "M1 1AE",
		ServicesOffered: "domestic",
	}

	_, err := service.Update(
		context.Background(),
		10,
		req,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if resolver.calls != 1 {
		t.Fatalf(
			"expected one resolver call, got %d",
			resolver.calls,
		)
	}

	if repo.updatedProfile == nil {
		t.Fatal("expected profile update")
	}

	if repo.updatedProfile.Latitude == nil ||
		repo.updatedProfile.Longitude == nil {
		t.Fatal("expected new coordinates")
	}

	if *repo.updatedProfile.Latitude != 53.4808 {
		t.Errorf("expected Manchester latitude")
	}

	if *repo.updatedProfile.Longitude != -2.2426 {
		t.Errorf("expected Manchester longitude")
	}
}

func TestService_Update_UnchangedLocationSkipsResolver(t *testing.T) {
	latitude := 53.4808
	longitude := -2.2426

	repo := &MockRepository{
		profile: &CleanerProfile{
			UserID:       10,
			Bio:          "Original biography",
			Location:     "Manchester",
			Country:      "UK",
			City:         "Manchester",
			Region:       "Greater Manchester",
			PostcodeArea: "M1 1AE",
			Latitude:     &latitude,
			Longitude:    &longitude,
		},
	}

	resolver := &mockLocationResolver{
		location: newManchesterLocation(),
	}

	service := NewService(repo)
	service.SetLocationResolver(resolver)

	req := UpdateProfileRequest{
		Bio:             "Updated biography",
		Location:        "Manchester",
		Country:         "UK",
		City:            "Manchester",
		Region:          "Greater Manchester",
		PostcodeArea:    "M1 1AE",
		ServicesOffered: "domestic",
	}

	_, err := service.Update(
		context.Background(),
		10,
		req,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if resolver.calls != 0 {
		t.Fatalf(
			"expected zero resolver calls, got %d",
			resolver.calls,
		)
	}

	if repo.updatedProfile == nil {
		t.Fatal("expected profile update")
	}

	if repo.updatedProfile.Latitude == nil ||
		*repo.updatedProfile.Latitude != latitude {
		t.Fatal("existing latitude should remain unchanged")
	}

	if repo.updatedProfile.Longitude == nil ||
		*repo.updatedProfile.Longitude != longitude {
		t.Fatal("existing longitude should remain unchanged")
	}
}

func TestService_Update_ResolverFailureDoesNotSave(t *testing.T) {
	latitude := 51.5074
	longitude := -0.0194

	repo := &MockRepository{
		profile: &CleanerProfile{
			UserID:       10,
			Bio:          "Professional cleaner",
			Location:     "London",
			Country:      "UK",
			City:         "London",
			Region:       "Greater London",
			PostcodeArea: "E14 5AB",
			Latitude:     &latitude,
			Longitude:    &longitude,
		},
	}

	resolver := &mockLocationResolver{
		err: geolocation.ErrLocationNotFound,
	}

	service := NewService(repo)
	service.SetLocationResolver(resolver)

	req := UpdateProfileRequest{
		Bio:             "Professional cleaner",
		Location:        "Manchester",
		Country:         "UK",
		City:            "Manchester",
		Region:          "Greater Manchester",
		PostcodeArea:    "INVALID",
		ServicesOffered: "domestic",
	}

	_, err := service.Update(
		context.Background(),
		10,
		req,
	)

	if !errors.Is(err, geolocation.ErrLocationNotFound) {
		t.Fatalf(
			"expected ErrLocationNotFound, got %v",
			err,
		)
	}

	if repo.updatedProfile != nil {
		t.Fatal("repository Update should not be called")
	}

	if repo.profile.Location != "London" {
		t.Fatalf(
			"original location was modified: %s",
			repo.profile.Location,
		)
	}

	if repo.profile.PostcodeArea != "E14 5AB" {
		t.Fatalf(
			"original postcode was modified: %s",
			repo.profile.PostcodeArea,
		)
	}

	if repo.profile.Latitude == nil ||
		*repo.profile.Latitude != latitude {
		t.Fatal("original latitude was modified")
	}

	if repo.profile.Longitude == nil ||
		*repo.profile.Longitude != longitude {
		t.Fatal("original longitude was modified")
	}

}
