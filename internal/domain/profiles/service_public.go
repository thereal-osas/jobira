package profiles

import "context"

// GetPublic returns a cleaner's profile as clients see it.
func (s *Service) GetPublic(ctx context.Context, userID uint) (*CleanerProfile, error) {
	if userID == 0 {
		return nil, ErrInvalidInput
	}

	return s.repo.GetPublicByUserID(ctx, userID)
}
