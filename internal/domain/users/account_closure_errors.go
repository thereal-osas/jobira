package users

import "errors"

var ErrProtectedAccountClosure = errors.New(
	"account is undergoing protected closure",
)
