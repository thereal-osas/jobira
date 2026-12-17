package adminaccess

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/rodrigueghenda/jobira/internal/security/identity"
	"github.com/rodrigueghenda/jobira/internal/transport/http/response"
)

func IsOperationsPath(path string) bool {
	return allowedOperationsRequest(http.MethodGet, path) ||
		allowedOperationsRequest(http.MethodPost, path)
}

func allowedOperationsRequest(method, path string) bool {
	if allowedVerificationRequest(method, path) {
		return true
	}

	if method == http.MethodGet {
		switch path {
		// The app reads the signed-in account on every load.
		case "/user/me",
			"/admin/operations/me",
			"/admin/operations/users",
			"/admin/operations/jobs",
			"/admin/operations/applications",
			"/admin/operations/bookings",
			"/admin/operations/reports",
			"/admin/operations/analytics",
			"/admin/operations/subscriptions", "/admin/operations/media", "/admin/operations/cleaner-reports":
			return true
		}

		return false
	}

	if method != http.MethodPost {
		return false
	}

	parts := strings.Split(path, "/")

	if len(parts) != 6 ||
		parts[0] != "" ||
		parts[1] != "admin" ||
		parts[2] != "operations" {
		return false
	}

	id, err := strconv.ParseUint(parts[4], 10, 64)

	if err != nil || id == 0 {
		return false
	}

	switch parts[3] {
	case "cleaner-reports":
		return parts[5] == "resolve" ||
			parts[5] == "dismiss"
	case "media":
		return parts[5] == "approve" ||
			parts[5] == "reject"
	case "users":
		return parts[5] == "suspend" ||
			parts[5] == "reactivate"
	case "jobs":
		return parts[5] == "pause"
	case "applications":
		return parts[5] == "flag"
	case "reports":
		return parts[5] == "review" || parts[5] == "resolve" || parts[5] == "dismiss"
	}

	return false
}

// allowedVerificationRequest lets restricted admins reach the document review
// queue. The routes themselves still require the verifications.review
// permission.
func allowedVerificationRequest(method, path string) bool {
	const prefix = "/admin/verifications"

	if !strings.HasPrefix(path, prefix) {
		return false
	}

	rest := strings.TrimPrefix(path, prefix)

	if method == http.MethodGet &&
		(rest == "" || rest == "/" || rest == "/pending") {
		return true
	}

	parts := strings.Split(rest, "/")

	if len(parts) < 2 || parts[0] != "" {
		return false
	}

	if id, err := strconv.ParseUint(parts[1], 10, 64); err != nil || id == 0 {
		return false
	}

	switch method {
	case http.MethodPatch:
		return len(parts) == 2
	case http.MethodGet:
		return len(parts) == 3 && parts[2] == "document"
	}

	return false
}

func IsolateRestrictedSession(
	next http.Handler,
) http.Handler {
	return http.HandlerFunc(func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		actor, err := identity.FromContext(r.Context())

		if err != nil {
			response.Error(w, 401, "unauthorized")
			return
		}

		if actor.Role == RestrictedRole &&
			!allowedOperationsRequest(
				r.Method, r.URL.Path,
			) {
			response.Error(w, 403, "forbidden")
			return
		}

		if actor.Role == "admin" &&
			r.Method == http.MethodDelete && !allowedPlanSoftDisable(r.URL.Path) {
			response.Error(w, 403, "administrator deletion prohibited")
			return
		}

		next.ServeHTTP(w, r)
	})
}

func allowedPlanSoftDisable(path string) bool {
	const prefix = "/admin/subscriptions/plans/"

	if len(path) <= len(prefix) ||
		path[:len(prefix)] != prefix {
		return false
	}

	id := path[len(prefix):]

	if id[0] == '0' {
		return false
	}

	for _, ch := range id {
		if ch < '0' || ch > '9' {
			return false
		}
	}

	return true
}
