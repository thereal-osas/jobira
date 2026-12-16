package middleware

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"

	jwtsecurity "github.com/rodrigueghenda/jobira/internal/security/jwt"
	"github.com/rodrigueghenda/jobira/internal/transport/http/response"
)

// LaunchGate keeps the platform closed before launch while the waitlist
// stays open. With waitlist mode off it does nothing.
//
// In waitlist mode anyone can reach the health check, the waitlist, sign-in
// and the launch status. Signing up is allowed only for team emails. Every
// other request needs a valid token for an admin or a team email; the
// normal auth middleware still checks suspension on protected routes.
type LaunchGate struct {
	waitlistMode bool
	issuer       *jwtsecurity.Issuer
	team         map[string]bool
}

func NewLaunchGate(waitlistMode bool, issuer *jwtsecurity.Issuer, teamEmails []string) *LaunchGate {
	team := make(map[string]bool, len(teamEmails))
	for _, email := range teamEmails {
		if email = normaliseEmail(email); email != "" {
			team[email] = true
		}
	}

	return &LaunchGate{waitlistMode: waitlistMode, issuer: issuer, team: team}
}

func normaliseEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func (g *LaunchGate) WaitlistMode() bool {
	return g.waitlistMode
}

// IsTeamEmail reports whether the email is on the team list.
func (g *LaunchGate) IsTeamEmail(email string) bool {
	return g.team[normaliseEmail(email)]
}

// HasFullAccess reports whether the request may use the whole platform:
// always in live mode, otherwise only for an admin or team token.
func (g *LaunchGate) HasFullAccess(r *http.Request) bool {
	if !g.waitlistMode {
		return true
	}

	claims := g.bearerClaims(r)
	if claims == nil {
		return false
	}

	return claims.Role == "admin" || g.IsTeamEmail(claims.Email)
}

func (g *LaunchGate) bearerClaims(r *http.Request) *jwtsecurity.Claims {
	parts := strings.SplitN(r.Header.Get("Authorization"), " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || g.issuer == nil {
		return nil
	}

	claims, err := g.issuer.Parse(strings.TrimSpace(parts[1]))
	if err != nil {
		return nil
	}

	return claims
}

// alwaysOpen lists what anyone can reach before launch.
func alwaysOpen(r *http.Request) bool {
	path := strings.TrimRight(r.URL.Path, "/")

	switch {
	case r.Method == http.MethodOptions:
		return true
	case path == "" || path == "/health" || path == "/ready" || path == "/launch":
		return r.Method == http.MethodGet
	case path == "/waitlist" || strings.HasPrefix(path, "/waitlist/"):
		return true
	case path == "/auth/login":
		return r.Method == http.MethodPost
	}

	return false
}

const maxRegisterPeek = 64 << 10

// teamRegistration reports whether a sign-up is for a team email. It reads
// the body and puts it back so the real handler still sees it.
func (g *LaunchGate) teamRegistration(r *http.Request) bool {
	if r.Method != http.MethodPost || strings.TrimRight(r.URL.Path, "/") != "/auth/register" || r.Body == nil {
		return false
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, maxRegisterPeek))
	r.Body = io.NopCloser(bytes.NewReader(body))
	if err != nil {
		return false
	}

	var payload struct {
		Email string `json:"email"`
	}
	if json.Unmarshal(body, &payload) != nil {
		return false
	}

	return g.IsTeamEmail(payload.Email)
}

func (g *LaunchGate) Middleware(next http.Handler) http.Handler {
	if !g.waitlistMode {
		return next
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if alwaysOpen(r) || g.teamRegistration(r) || g.HasFullAccess(r) {
			next.ServeHTTP(w, r)
			return
		}

		response.Error(w, http.StatusForbidden, "Jobira isn't open yet. Join the waitlist to hear when it launches near you.")
	})
}

// LaunchStatus answers GET /launch: the current mode and whether this
// request (with its token, if any) has full access.
func (g *LaunchGate) LaunchStatus(w http.ResponseWriter, r *http.Request) {
	mode := "live"
	if g.waitlistMode {
		mode = "waitlist"
	}

	response.JSON(w, http.StatusOK, map[string]any{
		"mode":        mode,
		"full_access": g.HasFullAccess(r),
	})
}
