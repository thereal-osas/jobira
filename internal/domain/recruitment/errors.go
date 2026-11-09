package recruitment

import "errors"

var ErrHireNotConfirmable = errors.New(
	"hire cannot be confirmed: check application, vacancy, company authorisation or duplicate outcome",
)
