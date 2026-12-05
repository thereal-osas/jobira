package propertyprofiles

import "errors"

var ErrPropertyLimitReached = errors.New(
	"property allowance exhausted",
)

type commercialPropertyCapacity struct {
	Limit      int
	Restricted bool
}

func resolveCommercialPropertyCapacity(
	family string,
	tier string,
	hasPaidAccess bool,
) (commercialPropertyCapacity, error) {
	switch family {
	case "household":
		limit := 1

		if hasPaidAccess {
			switch tier {
			case "standard":
				limit = 1
			case "premium":
				limit = 2
			default:
				return commercialPropertyCapacity{}, ErrForbidden
			}
		}

		return commercialPropertyCapacity{
			Limit:      limit,
			Restricted: true,
		}, nil

	case "business_client":
		if !hasPaidAccess {
			return commercialPropertyCapacity{
				Limit:      1,
				Restricted: true,
			}, nil
		}

		switch tier {
		case "standard":
			return commercialPropertyCapacity{
				Limit:      5,
				Restricted: true,
			}, nil

		case "premium":
			return commercialPropertyCapacity{
				Limit:      10,
				Restricted: true,
			}, nil

		default:
			return commercialPropertyCapacity{}, ErrForbidden
		}

	case "company":
		// Preserve the existing company property policy.
		return commercialPropertyCapacity{}, nil

	default:
		return commercialPropertyCapacity{}, ErrForbidden
	}
}

func enforceCommercialPropertyCapacity(
	capacity commercialPropertyCapacity,
	activeProperties int,
) error {
	if activeProperties < 0 {
		return ErrInvalidInput
	}

	if !capacity.Restricted {
		return nil
	}

	if capacity.Limit <= 0 {
		return ErrForbidden
	}

	if activeProperties >= capacity.Limit {
		return ErrPropertyLimitReached
	}

	return nil
}
