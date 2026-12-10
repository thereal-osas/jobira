package billing

import "errors"

var errCommercialRecoveryDeferred = errors.New(
	"commercial recovery deferred until authorization expiry",
)

func acknowledgeDeferredCommercialRecovery(err error) error {
	if errors.Is(err, errCommercialRecoveryDeferred) {
		return nil
	}

	return err
}
