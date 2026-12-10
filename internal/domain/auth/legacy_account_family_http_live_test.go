package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rodrigueghenda/jobira/internal/security/password"
)

func TestLiveLegacyIdentityHTTPRejections(t *testing.T) {
	repo := newLiveIdentityRepository(t)

	handler := NewHandler(NewService(repo, nil))

	const validPassword = "Jobira-Identity-Test-2026!"

	hash, err := password.Hash(validPassword)
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name             string
		role             string
		family           string
		requested        string
		suppliedPassword string
		suspended        bool
		expected         int
	}{
		{
			"wrong_password",
			"user", "", "solo",
			"incorrect-password", false,
			http.StatusUnauthorized,
		},
		{
			"admin_classification",
			"admin", "", "solo",
			validPassword, false,
			http.StatusConflict,
		},
		{
			"classified_switch",
			"cleaner", "solo", "duo",
			validPassword, false,
			http.StatusConflict,
		},
		{
			"classified_same_family",
			"cleaner", "solo", "solo",
			validPassword, false,
			http.StatusConflict,
		},
		{
			"household_to_business",
			"client", "household", "business_client",
			validPassword, false,
			http.StatusConflict,
		},
		{
			"business_to_household",
			"client", "business_client", "household",
			validPassword, false,
			http.StatusConflict,
		},
		{
			"cross_role",
			"cleaner", "", "recruiter",
			validPassword, false,
			http.StatusConflict,
		},
		{
			"suspended_account",
			"user", "", "solo",
			validPassword, true,
			http.StatusForbidden,
		},
		{
			"invalid_family",
			"user", "", "unknown",
			validPassword, false,
			http.StatusBadRequest,
		},
		{
			"administrator_family",
			"user", "", "admin",
			validPassword, false,
			http.StatusBadRequest,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()

			user := createLiveIdentityUser(
				t, repo, tc.role, tc.family,
			)

			_, err := repo.db.ExecContext(ctx, `
                UPDATE users
                SET password_hash = $2
                WHERE id = $1
            `, user.ID, hash)

			if err != nil {
				t.Fatal(err)
			}

			if tc.suspended {
				_, err := repo.db.ExecContext(ctx, `
                    UPDATE users
                    SET account_status = 'suspended'
                    WHERE id = $1
                `, user.ID)

				if err != nil {
					t.Fatal(err)
				}
			}

			body, err := json.Marshal(LoginRequest{
				Email:         user.Email,
				Password:      tc.suppliedPassword,
				AccountFamily: tc.requested,
			})

			if err != nil {
				t.Fatal(err)
			}

			request := httptest.NewRequest(
				http.MethodPost,
				"/auth/login",
				bytes.NewReader(body),
			)

			request.Header.Set(
				"Content-Type", "application/json",
			)

			recorder := httptest.NewRecorder()

			handler.Login(recorder, request)

			if recorder.Code != tc.expected {
				t.Fatalf(
					"got HTTP %d, want %d: %s",
					recorder.Code,
					tc.expected,
					recorder.Body.String(),
				)
			}

			saved, err := repo.GetUserByEmail(
				ctx, user.Email,
			)

			if err != nil {
				t.Fatal(err)
			}

			if saved.Role != tc.role ||
				saved.AccountFamily != tc.family {
				t.Fatal("rejected request changed identity")
			}

			var response map[string]interface{}

			if err := json.Unmarshal(
				recorder.Body.Bytes(), &response,
			); err != nil {
				t.Fatal(err)
			}

			if _, exists := response["token"]; exists {
				t.Fatal("rejected request returned token")
			}
		})
	}
}

func TestLiveLegacyIdentityHTTPUnknownFields(t *testing.T) {
	repo := newLiveIdentityRepository(t)

	handler := NewHandler(NewService(repo, nil))

	cases := []string{
		`{"email":"test@example.invalid","password":"test","role":"admin"}`,
		`{"email":"test@example.invalid","password":"test","user_id":1}`,
		`{"email":"test@example.invalid","password":"test","account_family":123}`,
		`{"email":"test@example.invalid","password":"test","account_status":"active"}`,
		`{"email":"test@example.invalid","password":"test","is_admin":true}`,
	}

	for _, body := range cases {
		request := httptest.NewRequest(
			http.MethodPost,
			"/auth/login",
			bytes.NewBufferString(body),
		)

		recorder := httptest.NewRecorder()

		handler.Login(recorder, request)

		if recorder.Code != http.StatusBadRequest {
			t.Fatalf(
				"unsafe request accepted: HTTP %d",
				recorder.Code,
			)
		}
	}
}

func TestLiveLegacyIdentityRepositoryInvalidInput(t *testing.T) {
	repo := newLiveIdentityRepository(t)

	cases := []struct {
		id     uint
		role   string
		family string
	}{
		{0, "cleaner", "solo"},
		{1, "admin", "solo"},
		{1, "client", "solo"},
		{1, "cleaner", "business_client"},
		{1, "cleaner", ""},
		{1, "cleaner", "unknown"},
		{1, "cleaner", " solo "},
	}

	for _, tc := range cases {
		err := repo.SelectLegacyAccountFamily(
			context.Background(),
			tc.id,
			tc.role,
			tc.family,
		)

		if err != ErrInvalidInput {
			t.Fatalf(
				"invalid repository request: got %v",
				err,
			)
		}
	}
}
