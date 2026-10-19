package middleware

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/rodrigueghenda/jobira/internal/security/identity"
	jwtsecurity "github.com/rodrigueghenda/jobira/internal/security/jwt"
	"github.com/rodrigueghenda/jobira/internal/transport/http/response"
)

type AccountStatusChecker interface {
	IsActive(
		ctx context.Context,
		userID uint,
	) (bool, error)
}

func Auth(
	jwtIssuer *jwtsecurity.Issuer,
	accountStatusChecker AccountStatusChecker,
) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				authHeader := r.Header.Get("Authorization")
				if authHeader == "" {
					response.Error(
						w,
						http.StatusUnauthorized,
						"missing authorization header",
					)
					return
				}

				parts := strings.SplitN(
					authHeader,
					" ",
					2,
				)
				if len(parts) != 2 ||
					!strings.EqualFold(parts[0], "Bearer") {
					response.Error(
						w,
						http.StatusUnauthorized,
						"invalid authorization header",
					)
					return
				}

				claims, err := jwtIssuer.Parse(parts[1])
				if err != nil {
					response.Error(
						w,
						http.StatusUnauthorized,
						"invalid or expired token",
					)
					return
				}

				userID, err := strconv.ParseUint(
					claims.Subject,
					10,
					64,
				)
				if err != nil || userID == 0 {
					response.Error(
						w,
						http.StatusUnauthorized,
						"invalid or expired token",
					)
					return
				}

				active, err := accountStatusChecker.IsActive(
					r.Context(),
					uint(userID),
				)
				if err != nil {
					response.Error(
						w,
						http.StatusUnauthorized,
						"account unavailable",
					)
					return
				}

				if !active {
					response.Error(
						w,
						http.StatusForbidden,
						"account is suspended",
					)
					return
				}

				ctx := identity.WithUser(
					r.Context(),
					identity.UserIdentity{
						UserID: uint(userID),
						Email:  claims.Email,
						Role:   claims.Role,
					},
				)

				next.ServeHTTP(
					w,
					r.WithContext(ctx),
				)
			},
		)
	}
}
