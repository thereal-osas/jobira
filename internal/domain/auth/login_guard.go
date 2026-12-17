package auth

import (
	"sync"
	"time"
)

const (
	loginFailureWindow = 15 * time.Minute

	// One address guessing one account's password.
	maxFailuresPerClient = 10

	// Every address together guessing one account's password. Much higher, so
	// a stranger can't easily lock someone out of their own account.
	maxFailuresPerAccount = 100

	// Failures are kept in memory, so cap how many keys can pile up.
	maxTrackedFailures = 50_000
)

type loginFailures struct {
	count   int
	resetAt time.Time
}

// loginGuard pauses sign-in for an account after too many wrong passwords.
type loginGuard struct {
	mu       sync.Mutex
	failures map[string]*loginFailures
	now      func() time.Time
}

func newLoginGuard() *loginGuard {
	return &loginGuard{failures: make(map[string]*loginFailures), now: time.Now}
}

func clientKey(email, clientIP string) string { return "c|" + clientIP + "|" + email }
func accountKey(email string) string          { return "a|" + email }

// retryAfter returns how long to wait before another attempt, or zero.
func (g *loginGuard) retryAfter(email, clientIP string) time.Duration {
	g.mu.Lock()
	defer g.mu.Unlock()

	now := g.now()

	for key, limit := range map[string]int{
		clientKey(email, clientIP): maxFailuresPerClient,
		accountKey(email):          maxFailuresPerAccount,
	} {
		if entry := g.failures[key]; entry != nil && entry.count >= limit && now.Before(entry.resetAt) {
			return entry.resetAt.Sub(now)
		}
	}

	return 0
}

func (g *loginGuard) recordFailure(email, clientIP string) {
	g.mu.Lock()
	defer g.mu.Unlock()

	now := g.now()

	if len(g.failures) >= maxTrackedFailures {
		for key, entry := range g.failures {
			if !now.Before(entry.resetAt) {
				delete(g.failures, key)
			}
		}
	}

	for _, key := range []string{clientKey(email, clientIP), accountKey(email)} {
		entry := g.failures[key]
		if entry == nil || !now.Before(entry.resetAt) {
			if entry == nil && len(g.failures) >= maxTrackedFailures {
				continue
			}

			g.failures[key] = &loginFailures{count: 1, resetAt: now.Add(loginFailureWindow)}
			continue
		}

		entry.count++
	}
}

// recordSuccess forgives this address's earlier mistakes. The account-wide
// count stays, so signing in doesn't reset an attack from elsewhere.
func (g *loginGuard) recordSuccess(email, clientIP string) {
	g.mu.Lock()
	defer g.mu.Unlock()

	delete(g.failures, clientKey(email, clientIP))
}
