package profiles

import (
	"context"

	"github.com/rodrigueghenda/jobira/internal/domain/geolocation"
)

// GetPublic returns a cleaner's profile as clients see it.
func (s *Service) GetPublic(ctx context.Context, userID uint) (*CleanerProfile, error) {
	if userID == 0 {
		return nil, ErrInvalidInput
	}

	profile, err := s.repo.GetPublicByUserID(ctx, userID)
	if err != nil || profile == nil {
		return profile, err
	}

	public := hideHomeAddress(*profile)
	return &public, nil
}

// hideHomeAddress keeps the area a cleaner works from but not their address.
func hideHomeAddress(profile CleanerProfile) CleanerProfile {
	profile.Location = geolocation.PublicPlace(profile.Location)
	profile.PostcodeArea = geolocation.PublicPlace(profile.PostcodeArea)
	profile.Latitude = geolocation.PublicCoordinate(profile.Latitude)
	profile.Longitude = geolocation.PublicCoordinate(profile.Longitude)

	return profile
}
