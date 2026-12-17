package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	jwtsecurity "github.com/rodrigueghenda/jobira/internal/security/jwt"
	"github.com/rodrigueghenda/jobira/internal/security/password"
)

func TestRegister_RejectsUnsafeInput(t *testing.T) {
	service := NewService(&MockRepository{}, jwtsecurity.NewIssuer("secret"))
	good := RegisterRequest{FullName: "Ada Client", Email: "ada@test.com", Password: "long-enough", AccountFamily: "household"}

	for name, test := range map[string]struct {
		change func(*RegisterRequest)
		want   error
	}{
		"short password":    {func(r *RegisterRequest) { r.Password = "1234567" }, ErrPasswordLength},
		"over bcrypt limit": {func(r *RegisterRequest) { r.Password = strings.Repeat("a", 73) }, ErrPasswordLength},
		"not an email":      {func(r *RegisterRequest) { r.Email = "ada" }, ErrInvalidEmail},
		"email header":      {func(r *RegisterRequest) { r.Email = "ada@test.com\r\nbcc:x@test.com" }, ErrInvalidEmail},
		"long name":         {func(r *RegisterRequest) { r.FullName = strings.Repeat("a", 101) }, ErrInvalidName},
		"admin":             {func(r *RegisterRequest) { r.AccountFamily = "admin" }, ErrInvalidInput},
	} {
		t.Run(name, func(t *testing.T) {
			req := good
			test.change(&req)
			if _, err := service.Register(context.Background(), req); !errors.Is(err, test.want) {
				t.Fatalf("got %v, want %v", err, test.want)
			}
		})
	}
}

func TestUserJSONHasNoPasswordHash(t *testing.T) {
	body, err := json.Marshal(User{PasswordHash: "the-hash"})
	if err != nil || strings.Contains(string(body), "the-hash") {
		t.Fatalf("password hash in JSON: %s (%v)", body, err)
	}
}

func TestLogin_PausesAfterTooManyWrongPasswords(t *testing.T) {
	hash, err := password.Hash("right-password")
	if err != nil {
		t.Fatal(err)
	}

	handler := NewHandler(NewService(&MockRepository{
		GetUserByEmailFunc: func(_ context.Context, email string) (*User, error) {
			return &User{ID: 1, Email: email, PasswordHash: hash, Role: "client", AccountStatus: "active"}, nil
		},
	}, jwtsecurity.NewIssuer("secret")))
	now := time.Now()
	handler.guard.now = func() time.Time { return now }

	ip := "203.0.113.1"
	handler.SetClientIP(func(*http.Request) string { return ip })

	login := func(pass string) int {
		rec := httptest.NewRecorder()
		handler.Login(rec, httptest.NewRequest(http.MethodPost, "/auth/login",
			strings.NewReader(`{"email":"Ada@test.com","password":"`+pass+`"}`)))
		return rec.Code
	}

	for i := 0; i < maxFailuresPerClient; i++ {
		if code := login("wrong-password"); code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: got %d", i+1, code)
		}
	}

	if code := login("right-password"); code != http.StatusTooManyRequests {
		t.Fatalf("expected the pause to apply, got %d", code)
	}

	ip = "203.0.113.2"
	if code := login("right-password"); code != http.StatusOK {
		t.Fatalf("the owner elsewhere should still get in, got %d", code)
	}

	ip = "203.0.113.1"
	now = now.Add(loginFailureWindow)
	if code := login("right-password"); code != http.StatusOK {
		t.Fatalf("expected the pause to end, got %d", code)
	}
}
