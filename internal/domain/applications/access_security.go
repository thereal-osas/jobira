package applications

import "context"

type applicationAccessCheck func(context.Context, uint) error

func evaluateApplicationAccess(
	ctx context.Context,
	cleanerID uint,
	checks ...applicationAccessCheck,
) error {
	if cleanerID == 0 {
		return ErrInvalidInput
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	for _, check := range checks {
		if check == nil {
			continue
		}

		if err := check(ctx, cleanerID); err != nil {
			return err
		}
	}

	return nil
}

func (s *Service) ensureApplicationAccess(
	ctx context.Context,
	cleanerID uint,
) error {
	var primary applicationAccessCheck
	var legacy applicationAccessCheck

	if s.subscriptionaccess != nil {
		primary = s.subscriptionaccess.EnsureCanApply
	}

	if s.usageService != nil {
		legacy = s.usageService.CanApply
	}

	return evaluateApplicationAccess(
		ctx,
		cleanerID,
		primary,
		legacy,
	)
}
